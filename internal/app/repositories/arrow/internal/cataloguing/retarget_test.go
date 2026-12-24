package cataloguing_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/cataloguing"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	stableRow  = domain.Namespace("github.com/u/r@stable")
	nightlyRow = domain.Namespace("github.com/u/r@nightly")
)

var nightlyTarget = domain.Available{Ref: "nightly", Commit: "c9"}

func releaseAt(
	target domain.Available,
) models.Release {
	return models.Release{
		SelectorKind: domain.SelectorPointerChannel,
		Target:       target,
		Manifest:     []byte("nightly"),
		Filename:     "ARROW.md",
	}
}

func storeFailing(
	err error,
) *arrowStoreMocks.MockCQRS {
	return &arrowStoreMocks.MockCQRS{
		ResolveReleaseFn: func(context.Context, domain.Namespace, models.Release) (*domain.Arrow, error) {
			return nil, err
		},
	}
}

func storeWithNightly() *arrowStoreMocks.MockCQRS {
	return &arrowStoreMocks.MockCQRS{
		ResolveReleaseFn: func(_ context.Context, ns domain.Namespace, release models.Release) (*domain.Arrow, error) {
			target := release.Target
			return &domain.Arrow{
				Namespace:    ns,
				ArrowMeta:    domain.ArrowMeta{Name: "Nightly"},
				SelectorKind: release.SelectorKind,
				Resolved:     domain.Resolved{Ref: target.Ref, Commit: target.Commit, Fingerprint: target.Commit},
			}, nil
		},
	}
}

func seedInstalled(
	t *testing.T,
	rows asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
	at time.Time,
) {
	t.Helper()
	ctx := context.Background()
	_, err := rows.SendWait(ctx, arrowcmds.AddArrow{Namespace: ns, DirectInstall: true})
	require.NoError(t, err)
	_, err = rows.SendWait(ctx, arrowcmds.MarkInstalled{Namespace: ns, InstalledAt: at})
	require.NoError(t, err)
}

func TestRetarget_NewRow(
	t *testing.T,
) {
	ctx := context.Background()
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	rows := newTestAsynxArrow(t)
	seedInstalled(t, rows, stableRow, at)
	catalog := newCataloguing(storeWithNightly(), rows)

	require.NoError(t, catalog.Retarget(ctx, stableRow, nightlyRow, releaseAt(nightlyTarget)))

	got, err := rows.Get(ctx, nightlyRow.String())
	require.NoError(t, err)
	assert.Equal(t, domain.Arrow{
		Namespace:     nightlyRow,
		ArrowMeta:     domain.ArrowMeta{Name: "Nightly"},
		InstalledAt:   at,
		UserInstalled: true,
		SelectorKind:  domain.SelectorPointerChannel,
		Resolved:      domain.Resolved{Ref: "nightly", Commit: "c9", Fingerprint: "c9"},
		SwitchedFrom:  stableRow,
	}, got)
	kept, err := rows.Exists(ctx, stableRow.String())
	require.NoError(t, err)
	assert.True(t, kept)
}

func changesNothing(
	context.Context,
	cataloguing.Cataloguing,
) error {
	return nil
}

func removesStable(
	ctx context.Context,
	catalog cataloguing.Cataloguing,
) error {
	return catalog.Remove(ctx, stableRow)
}

func TestRetarget_Again(
	t *testing.T,
) {
	tests := []struct {
		name   string
		after  func(ctx context.Context, catalog cataloguing.Cataloguing) error
		from   domain.Namespace
		target domain.Available
		want   error
	}{
		{name: "with the old row still there", after: changesNothing, from: stableRow, target: nightlyTarget},
		{name: "with the old row gone", after: removesStable, from: stableRow, target: nightlyTarget},
		{
			name:   "with the commit in capitals",
			after:  changesNothing,
			from:   stableRow,
			target: domain.Available{Ref: "nightly", Commit: "C9"},
		},
		{
			name:   "to another release",
			after:  changesNothing,
			from:   stableRow,
			target: domain.Available{Ref: "nightly", Commit: "c10"},
			want:   apperrors.ErrAlreadyExists,
		},
		{
			name:   "from another row",
			after:  changesNothing,
			from:   "github.com/u/r@beta",
			target: nightlyTarget,
			want:   apperrors.ErrAlreadyExists,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			rows := newTestAsynxArrow(t)
			seedInstalled(t, rows, stableRow, time.Now())
			catalog := newCataloguing(storeWithNightly(), rows)
			require.NoError(t, catalog.Retarget(ctx, stableRow, nightlyRow, releaseAt(nightlyTarget)))
			require.NoError(t, tt.after(ctx, catalog))
			before, err := rows.Get(ctx, nightlyRow.String())
			require.NoError(t, err)

			err = catalog.Retarget(ctx, tt.from, nightlyRow, releaseAt(tt.target))

			require.ErrorIs(t, err, tt.want)
			after, err := rows.Get(ctx, nightlyRow.String())
			require.NoError(t, err)
			assert.Equal(t, before, after)
		})
	}
}

func TestRetarget_Refused(
	t *testing.T,
) {
	tests := []struct {
		name   string
		store  *arrowStoreMocks.MockCQRS
		from   domain.Namespace
		to     domain.Namespace
		target domain.Available
		want   error
	}{
		{
			name:   "the same version",
			store:  storeWithNightly(),
			from:   stableRow,
			to:     stableRow,
			target: nightlyTarget,
			want:   apperrors.ErrInvalidNamespace,
		},
		{
			name:   "another arrow",
			store:  storeWithNightly(),
			from:   stableRow,
			to:     "github.com/u/other@nightly",
			target: nightlyTarget,
			want:   apperrors.ErrInvalidNamespace,
		},
		{
			name:   "a target without a commit",
			store:  storeWithNightly(),
			from:   stableRow,
			to:     nightlyRow,
			target: domain.Available{Ref: "nightly"},
			want:   apperrors.ErrInvalidNamespace,
		},
		{
			name:   "a target without a ref",
			store:  storeWithNightly(),
			from:   stableRow,
			to:     nightlyRow,
			target: domain.Available{Commit: "c9"},
			want:   apperrors.ErrInvalidNamespace,
		},
		{
			name:   "a row that isn't there",
			store:  storeWithNightly(),
			from:   "github.com/u/r@beta",
			to:     nightlyRow,
			target: nightlyTarget,
			want:   apperrors.ErrNotFound,
		},
		{
			name:   "a manifest that can't be read",
			store:  storeFailing(apperrors.ErrInvalidManifest),
			from:   stableRow,
			to:     nightlyRow,
			target: nightlyTarget,
			want:   apperrors.ErrInvalidManifest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			rows := newTestAsynxArrow(t)
			seedInstalled(t, rows, stableRow, time.Now())
			before, err := rows.Get(ctx, stableRow.String())
			require.NoError(t, err)

			err = newCataloguing(tt.store, rows).Retarget(ctx, tt.from, tt.to, releaseAt(tt.target))

			require.ErrorIs(t, err, tt.want)
			after, err := rows.Get(ctx, stableRow.String())
			require.NoError(t, err)
			assert.Equal(t, before, after)
			made, err := rows.Exists(ctx, nightlyRow.String())
			require.NoError(t, err)
			assert.False(t, made)
		})
	}
}

func TestRetarget_CommitInCapitals_IsNoRowName(
	t *testing.T,
) {
	rows := newTestAsynxArrow(t)
	seedInstalled(t, rows, stableRow, time.Now())
	release := releaseAt(domain.Available{Ref: "abcdef1", Commit: "abcdef1"})
	release.SelectorKind = domain.SelectorCommit

	err := newCataloguing(storeWithNightly(), rows).Retarget(context.Background(), stableRow, "github.com/u/r@ABCDEF1", release)

	require.ErrorIs(t, err, apperrors.ErrInvalidNamespace)
}

func TestRetarget_ARowAppearsWhileTheManifestIsRead(
	t *testing.T,
) {
	ctx := context.Background()
	rows := newTestAsynxArrow(t)
	seedInstalled(t, rows, stableRow, time.Now())
	store := storeWithNightly()
	resolve := store.ResolveReleaseFn
	store.ResolveReleaseFn = func(ctx context.Context, ns domain.Namespace, release models.Release) (*domain.Arrow, error) {
		seedDependencyRow(t, rows, nightlyRow)
		return resolve(ctx, ns, release)
	}

	err := newCataloguing(store, rows).Retarget(ctx, stableRow, nightlyRow, releaseAt(nightlyTarget))

	require.ErrorIs(t, err, apperrors.ErrAlreadyExists)
}

type failingRows struct {
	asynx.Asynx[domain.Arrow]
	getErr  error
	sendErr error
}

func (r *failingRows) Get(
	ctx context.Context,
	id string,
) (domain.Arrow, error) {
	if r.getErr != nil {
		return domain.Arrow{}, r.getErr
	}
	return r.Asynx.Get(ctx, id)
}

func (r *failingRows) SendWait(
	context.Context,
	asynxModels.Command[domain.Arrow],
) (asynxModels.Event[domain.Arrow], error) {
	return asynxModels.Event[domain.Arrow]{}, r.sendErr
}

func TestRetarget_EventStoreFailure_KeepsItsCause(
	t *testing.T,
) {
	full := errors.New("disk full")
	tests := []struct {
		name string
		rows failingRows
	}{
		{name: "reading", rows: failingRows{getErr: full}},
		{name: "writing", rows: failingRows{sendErr: full}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.rows.Asynx = newTestAsynxArrow(t)
			seedInstalled(t, tt.rows.Asynx, stableRow, time.Now())

			err := newCataloguing(storeWithNightly(), &tt.rows).Retarget(
				context.Background(), stableRow, nightlyRow, releaseAt(nightlyTarget),
			)

			assert.ErrorIs(t, err, full)
		})
	}
}

func TestANameThatCannotBeReleased_GetsNoRow(
	t *testing.T,
) {
	rows := newTestAsynxArrow(t)
	seedInstalled(t, rows, stableRow, time.Now())
	store := storeWithNightly()
	store.ListRepositoryFn = func(
		context.Context,
		domain.Namespace,
	) ([]domain.Arrow, error) {
		return nil, assert.AnError
	}
	catalog := newCataloguing(store, rows)

	retargetErr := catalog.Retarget(t.Context(), stableRow, nightlyRow, releaseAt(nightlyTarget))
	addErr := catalog.Add(t.Context(), nightlyRow)

	require.ErrorIs(t, retargetErr, assert.AnError)
	require.ErrorIs(t, addErr, assert.AnError)
	isListed, err := rows.Exists(t.Context(), nightlyRow.String())
	require.NoError(t, err)
	assert.False(t, isListed)
}

func asItIsNamed(
	_ context.Context,
	ns domain.Namespace,
) (domain.Namespace, *domain.Arrow, error) {
	return ns, &domain.Arrow{Namespace: ns}, nil
}

func bothRows(
	context.Context,
	domain.Namespace,
) ([]domain.Arrow, error) {
	return []domain.Arrow{{Namespace: stableRow}, {Namespace: nightlyRow}}, nil
}

func TestARowThatIsListed_AddedOrInstalledAgain_BelongsToThePerson(
	t *testing.T,
) {
	for name, again := range map[string]func(
		catalog cataloguing.Cataloguing,
	) error{
		"added":     func(catalog cataloguing.Cataloguing) error { return catalog.Add(t.Context(), stableRow) },
		"installed": func(catalog cataloguing.Cataloguing) error { return catalog.MarkUserInstalled(t.Context(), stableRow) },
	} {
		t.Run(name, func(t *testing.T) {
			rows := newTestAsynxArrow(t)
			seedInstalled(t, rows, stableRow, time.Now())
			store := storeWithNightly()
			store.ResolveInstallFn = asItIsNamed
			catalog := newCataloguing(store, rows)
			require.NoError(t, catalog.Retarget(t.Context(), stableRow, nightlyRow, releaseAt(nightlyTarget)))
			store.ListRepositoryFn = bothRows

			require.NoError(t, again(catalog))

			got, err := rows.Get(t.Context(), nightlyRow.String())
			require.NoError(t, err)
			assert.Empty(t, got.SwitchedFrom)
		})
	}
}
