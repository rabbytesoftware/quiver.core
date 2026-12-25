package arrow_test

import (
	"context"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestRecordApp_ReachesTheListAndTheStream(
	t *testing.T,
) {
	ctx := context.Background()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	announced := make(announcements, 2)
	cat, err := arrowRepo.New(db, axArrow, &mocks.Vault{}, nil, announced)
	require.NoError(t, err)
	open := domainStep.NewRunStep("Start", `exec "${ARROW_APP}"`, false, "", true)
	_, err = axArrow.SendWait(ctx, arrowcmds.AddArrow{
		Namespace: testNs(),
		Targets: map[domain.OS]domain.Target{
			domain.OSLinuxAMD64: {Lifecycle: domain.TargetLifecycle{Execute: domainStep.StepList{open}}},
		},
	})
	require.NoError(t, err)
	added := <-announced

	require.NoError(t, cat.RecordApp(ctx, testNs(), new(false)))

	recorded := <-announced
	listed, err := cat.List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Len(t, listed[0].Versions, 1)
	assert.True(t, added.Startable(domain.OSLinuxAMD64))
	assert.False(t, recorded.Startable(domain.OSLinuxAMD64))
	assert.False(t, listed[0].Metadata.Startable(domain.OSLinuxAMD64))
	assert.False(t, listed[0].Versions[0].Metadata.Startable(domain.OSLinuxAMD64))
}

func TestRecordApp_UnknownArrow_IsRefused(
	t *testing.T,
) {
	cat, _ := newReadModelCatalog(t)

	require.ErrorIs(t, cat.RecordApp(context.Background(), testNs(), new(true)), asynxModels.ErrValidation)
}

func TestRefreshedManifest_IsAnnouncedWithWhatIsRecordedOfTheApp(
	t *testing.T,
) {
	testCases := []struct {
		name string
		rows []arrowcmds.AddArrow
		want *bool
	}{
		{name: "of a row", rows: []arrowcmds.AddArrow{{Namespace: testNs(), AppPlaced: new(false)}}, want: new(false)},
		{name: "of an arrow without a row"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cat, announced := refreshing(t, tc.rows)

			_, err := cat.ResolveManifest(context.Background(), testNs())

			require.NoError(t, err)
			assert.Equal(t, tc.want, (<-announced).AppPlaced)
		})
	}
}

func refreshing(
	t *testing.T,
	rows []arrowcmds.AddArrow,
) (arrowRepo.Arrow, announcements) {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	for _, row := range rows {
		_, err = axArrow.SendWait(context.Background(), row)
		require.NoError(t, err)
	}
	stale := vault.ManifestFile{Content: []byte("stale")}
	held := &mocks.Vault{GetArrowErr: vault.ErrStale, GetArrowFile: stale}
	fresh := &mocks.Manifold{ParseArrowResult: &domain.Arrow{}, ResolveArrowResult: &domain.Arrow{}}
	announced := make(announcements, 1)
	cat, err := arrowRepo.New(db, axArrow, held, fresh, announced)
	require.NoError(t, err)
	return cat, announced
}
