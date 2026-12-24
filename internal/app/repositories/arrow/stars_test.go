package arrow_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type announcements chan apphub.ArrowEvent

func (a announcements) BroadcastArrow(
	event apphub.ArrowEvent,
) {
	a <- event
}

func (a announcements) BroadcastArrowRuntime(
	_ domainRuntime.ArrowRuntime,
) {
}

func (a announcements) BroadcastCollection(
	_ apphub.CollectionEvent,
) {
}

func TestNew_ARefreshedManifestIsAnnouncedWithItsStars(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	hub := make(announcements, 1)
	cat, err := arrowRepo.New(db, newTestAsynxArrow(t), &mocks.Vault{
		GetArrowErr:     vault.ErrStale,
		GetArrowFile:    vault.ManifestFile{Content: []byte("stale")},
		FindStarsResult: new(42),
	}, &mocks.Manifold{
		ParseArrowResult:   &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Stale"}},
		ResolveArrowResult: &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Fresh"}},
	}, hub)
	require.NoError(t, err)

	_, err = cat.ResolveManifest(context.Background(), testNs())

	require.NoError(t, err)
	assert.Equal(t, apphub.ArrowEvent{
		Kind:  apphub.CatalogUpserted,
		Arrow: domain.Arrow{Namespace: testNs(), ArrowMeta: domain.ArrowMeta{Name: "Fresh"}, Stars: new(42)},
	}, <-hub)
}

func TestGetDetail_ShowsStars(
	t *testing.T,
) {
	testCases := []struct {
		name string
		row  *int
		want *int
	}{
		{name: "the row's own", row: new(120), want: new(120)},
		{name: "what a search found when the row has none", want: new(42)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := &arrowStoreMocks.MockCQRS{
				GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
					return &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: testNs(), Stars: tc.row}}, nil
				},
			}
			cat := arrowRepo.NewTestable(r, newTestAsynxArrow(t), &mocks.Vault{FindStarsResult: new(42)}, nil)

			view, err := cat.GetDetail(context.Background(), testNs())

			require.NoError(t, err)
			assert.Equal(t, &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: testNs(), Stars: tc.want}}, view)
		})
	}
}

func TestGetDetail_ChecksTheStarsOfACataloguedArrow(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	_, err := axArrow.SendWait(context.Background(), arrowcmds.AddArrow{Namespace: ns})
	require.NoError(t, err)
	projected := make(chan domain.Arrow, 1)
	r := &arrowStoreMocks.MockCQRS{
		GetDetailFn: func(context.Context, domain.Namespace) (*models.ArrowDetailView, error) {
			return &models.ArrowDetailView{Metadata: domain.Arrow{Namespace: ns}}, nil
		},
		ListFn: func(context.Context, *bool) ([]models.ArrowView, error) {
			return []models.ArrowView{{
				Namespace: ns.BareNamespace(),
				Versions:  []models.VersionView{{Namespace: ns, Metadata: domain.Arrow{Namespace: ns}}},
			}}, nil
		},
		ProjectFn: func(_ context.Context, arrow domain.Arrow) error {
			projected <- arrow
			return nil
		},
	}
	hub := &recordingHub{}
	m := &mocks.Manifold{RepoMetadataResult: domain.RepoMetadata{Stars: new(120)}}
	cat, err := arrowRepo.NewTestableProjecting(r, axArrow, &mocks.Vault{}, m, hub)
	require.NoError(t, err)
	before := time.Now()

	_, err = cat.GetDetail(context.Background(), ns)
	require.NoError(t, err)
	require.NoError(t, cat.Shutdown(context.Background()))

	got := <-projected
	assert.Equal(t, new(120), got.Stars)
	assert.False(t, got.StarsCheckedAt.Before(before))
	assert.Equal(t, []apphub.ArrowEvent{{Kind: apphub.CatalogUpserted, Arrow: got}}, hub.events)
}
