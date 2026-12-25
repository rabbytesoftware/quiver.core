package deps

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type syncCase struct {
	name       string
	diff       models.DepDiff
	markErr    error
	state      domain.ArrowState
	stateErr   error
	wantMarked *domainRuntime.DepSyncInfo
	wantSynced bool
	wantErr    error
}

func TestSyncTargetDeps_LandsTheDiffThenSyncsWhatIsPending(
	t *testing.T,
) {
	boom := errors.New("boom")
	added := domain.Namespace("github.com/user/new@v1")
	removed := domain.Namespace("github.com/user/old@v1")

	testCases := []syncCase{
		{name: "no change on a ready row syncs nothing", state: domain.ArrowStateReady},
		{
			name:       "a changed target lands pending and syncs it",
			diff:       models.DepDiff{Added: []domain.DependencyEdge{{Namespace: added.WithRef("default"), Constraint: added.Ref()}}, Removed: []domain.DependencyEdge{{Namespace: removed.WithRef("default"), Constraint: removed.Ref()}}},
			state:      domain.ArrowStateOutdated,
			wantMarked: &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{added}, RemovedDeps: []domain.Namespace{removed}},
			wantSynced: true,
		},
		{name: "an outdated row syncs what an earlier attempt left", state: domain.ArrowStateOutdated, wantSynced: true},
		{
			name:       "a change that cannot be recorded fails",
			diff:       models.DepDiff{Added: []domain.DependencyEdge{{Namespace: added.WithRef("default"), Constraint: added.Ref()}}},
			markErr:    boom,
			wantMarked: &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{added}, RemovedDeps: []domain.Namespace{}},
			wantErr:    boom,
		},
		{name: "a state that cannot be read fails", stateErr: boom, wantErr: boom},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkSync(t, tc) })
	}
}

func checkSync(
	t *testing.T,
	tc syncCase,
) {
	var marked *domainRuntime.DepSyncInfo
	synced := false
	rt := &mocks.MockRuntime{
		MarkOutdatedFn: func(_ context.Context, _ domain.Namespace, a, r []domain.Namespace) error {
			marked = &domainRuntime.DepSyncInfo{AddedDeps: a, RemovedDeps: r}
			return tc.markErr
		},
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			return tc.state, tc.stateErr
		},
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			synced = true
			return &domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateOutdated}, nil
		},
	}
	g := &mocks.MockGraph{DiffDepsFn: func(_, _ *domain.Arrow) models.DepDiff { return tc.diff }}
	uc := newUC(&mocks.MockArrow{}, rt, g)

	err := uc.deps.SyncTargetDeps(context.Background(), downloadjob.Job{Namespace: rollingRow}, &domain.Arrow{}, &domain.Arrow{})

	require.ErrorIs(t, err, tc.wantErr)
	assert.Equal(t, tc.wantMarked, marked)
	assert.Equal(t, tc.wantSynced, synced)
}

func TestRuntimeSyncDeps_AddedDepIsItsOwnRow_IsRefused(t *testing.T) {
	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{
				Ref:            ns,
				State:          domain.ArrowStateOutdated,
				PendingDepSync: &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{rollingRow.BareNamespace()}},
			}, nil
		},
	}
	a := &mocks.MockArrow{
		AddDependencyFn: func(context.Context, domain.Namespace) (domain.Namespace, error) { return rollingRow, nil },
	}

	err := newUC(a, rt, &mocks.MockGraph{}).syncDeps(context.Background(), rollingRow)

	require.ErrorIs(t, err, apperrors.ErrInvalidManifest)
}

func TestSyncDeps_WhatCannotBeMarkedAsDropped_StopsTheUpdate(
	t *testing.T,
) {
	uc, uninstalled := orphanFixture(rollingRow, &domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{declaredCommitDep}})
	uc.arrow.(*mocks.MockArrow).MarkDroppedFn = func(
		context.Context,
		domain.Namespace,
	) error {
		return assert.AnError
	}

	require.ErrorIs(t, uc.syncDeps(t.Context(), rollingRow), assert.AnError)

	assert.Empty(t, *uninstalled)
}

func TestSyncTargetDeps_AChangedSelectorIsInstalledUnlessTheRowThatIsThereAnswers(
	t *testing.T,
) {
	const library = domain.Namespace("github.com/acme/library")
	testCases := []struct {
		name       string
		after      string
		catalogued error
		want       *domainRuntime.DepSyncInfo
		err        error
	}{
		{"another selector", "v2.*", nil, &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{library + "@v2.*"}, RemovedDeps: []domain.Namespace{library + "@v1.*"}}, nil},
		{"any version, and one is there", "", nil, &domainRuntime.DepSyncInfo{RemovedDeps: []domain.Namespace{library + "@v1.*"}}, nil},
		{"any version, and none is there", "", apperrors.ErrNotFound, &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{library}, RemovedDeps: []domain.Namespace{library + "@v1.*"}}, nil},
		{"the library can't be read", "", assert.AnError, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			changed := models.ConstrainedDep{Namespace: library, OldConstraint: "v1.*", NewConstraint: tc.after}
			got, err := pendingFor(t, changed, tc.catalogued)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func pendingFor(
	t *testing.T,
	changed models.ConstrainedDep,
	catalogued error,
) (pending *domainRuntime.DepSyncInfo, err error) {
	t.Helper()
	runtime := &mocks.MockRuntime{MarkOutdatedFn: func(
		_ context.Context,
		_ domain.Namespace,
		added []domain.Namespace,
		removed []domain.Namespace,
	) error {
		pending = &domainRuntime.DepSyncInfo{AddedDeps: added, RemovedDeps: removed}
		return nil
	}}
	arrow := &mocks.MockArrow{ResolveCataloguedFn: func(
		_ context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error) {
		return ns, catalogued
	}}
	graph := &mocks.MockGraph{DiffDepsFn: func(
		*domain.Arrow,
		*domain.Arrow,
	) models.DepDiff {
		return models.DepDiff{Constrained: []models.ConstrainedDep{changed}}
	}}
	uc := newUC(arrow, runtime, graph)
	err = uc.deps.SyncTargetDeps(t.Context(), downloadjob.Job{Namespace: rollingRow}, &domain.Arrow{}, &domain.Arrow{})
	if err != nil {
		return pending, err
	}
	_, err = uc.deps.OrdersOf(t.Context(), downloadjob.Job{}, models.DepDiff{Constrained: []models.ConstrainedDep{changed}})
	return pending, err
}

func TestSyncDeps_WhatAnUpdateBringsIsMarkedUntilItIsRecorded(
	t *testing.T,
) {
	const added, installed = domain.Namespace("github.com/acme/added@stable"), domain.Namespace("github.com/acme/installed@stable")
	uc, _ := orphanFixture(rollingRow, &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{added, installed}})
	uc.arrow.(*mocks.MockArrow).ListFn = libraryOf(added, installed)
	log := []string{}
	uc.arrow.(*mocks.MockArrow).MarkDroppedFn = func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		log = append(log, "mark "+ns.String())
		return nil
	}
	rt := uc.deps.runtime.(*mocks.MockRuntime)
	rt.GetStateFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error) {
		return map[domain.Namespace]domain.ArrowState{added: domain.ArrowStateAbsent, installed: domain.ArrowStateReady}[ns], nil
	}
	rt.BeginInstallFn = func(
		_ context.Context,
		order domainRuntime.RunOrder,
	) error {
		log = append(log, "install "+order.Namespace.String())
		return assert.AnError
	}

	require.ErrorIs(t, uc.syncDeps(t.Context(), rollingRow), assert.AnError)
	require.NoError(t, uc.deps.bring(t.Context(), downloadjob.Job{}, installed))

	assert.Equal(t, []string{"mark " + added.String(), "install " + added.String()}, log)
}

func TestBring_WhatFailsInstallsNothing(
	t *testing.T,
) {
	const added = domain.Namespace("github.com/acme/added@stable")
	testCases := []struct {
		name     string
		stateErr error
		markErr  error
	}{
		{"its state can't be read", assert.AnError, nil},
		{"it can't be marked", nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			a := &mocks.MockArrow{MockLibrary: mocks.MockLibrary{ListFn: libraryOf(added)}}
			a.MarkDroppedFn = answering(tc.markErr)
			rt := &mocks.MockRuntime{GetStateFn: stateOrError(domain.ArrowStateAbsent, tc.stateErr)}

			require.ErrorIs(t, newUC(a, rt, &mocks.MockGraph{}).deps.bring(t.Context(), downloadjob.Job{}, added), assert.AnError)
		})
	}
}

func stateOrError(
	state domain.ArrowState,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (domain.ArrowState, error) {
		return state, err
	}
}

func answering(
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return func(
		context.Context,
		domain.Namespace,
	) error {
		return err
	}
}
