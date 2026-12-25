package deps

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

type syncing struct {
	pending     *domainRuntime.DepSyncInfo
	diff        models.DepDiff
	declared    []domain.Namespace
	plans       map[domain.Namespace]models.Plan
	installed   []domain.Namespace
	runtimeErr  error
	markErr     error
	addErr      error
	resolveErr  error
	stateErr    error
	installErr  error
	resolvedErr error

	marked []domainRuntime.DepSyncInfo
	log    []string
}

func (s *syncing) deps() *deps {
	arrow := &mocks.MockArrow{
		AddDependencyFn: func(_ context.Context, declared domain.Namespace) (domain.Namespace, error) {
			if declared.Ref() != "" {
				return declared, s.addErr
			}
			return declared.WithRef(rollingRow.Ref()), s.addErr
		},
	}
	runtime := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{Ref: ns, PendingDepSync: s.pending}, s.runtimeErr
		},
		MarkOutdatedFn: func(_ context.Context, _ domain.Namespace, added, removed []domain.Namespace) error {
			s.marked = append(s.marked, domainRuntime.DepSyncInfo{AddedDeps: added, RemovedDeps: removed})
			return s.markErr
		},
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
			if slices.Contains(s.installed, ns) {
				return domain.ArrowStateReady, s.stateErr
			}
			return domain.ArrowStateAbsent, s.stateErr
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			ended := make(chan domainRuntime.ArrowRuntime, 1)
			ended <- domainRuntime.ArrowRuntime{}
			return ended, func() {}, nil
		},
		BeginInstallFn: func(_ context.Context, order domainRuntime.RunOrder) error {
			s.log = append(s.log, "install "+order.Namespace.String())
			s.installed = append(s.installed, order.Namespace)
			return s.installErr
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			s.log = append(s.log, "uninstall "+ns.String())
			return nil
		},
	}
	graph := &mocks.MockGraph{
		DiffDepsFn: func(_, _ *domain.Arrow) models.DepDiff { return s.diff },
		DeclaredFn: func(*domain.Arrow) []domain.Namespace { return s.declared },
		ResolveFn: func(_ context.Context, ns domain.Namespace) (models.Plan, error) {
			if ns == rollingRow {
				return s.plans[ns], s.resolveErr
			}
			return s.plans[ns], s.resolvedErr
		},
	}
	return newUC(arrow, runtime, graph).deps
}

func TestSyncTargetDeps(
	t *testing.T,
) {
	tests := []struct {
		name   string
		given  syncing
		marked []domainRuntime.DepSyncInfo
		log    []string
	}{
		{name: "nothing changes"},
		{
<<<<<<< HEAD
			name:  "nothing changes, and an earlier update left nothing",
			given: syncing{pending: &domainRuntime.DepSyncInfo{}},
=======
			name:       "a changed target lands pending and syncs it",
			diff:       models.DepDiff{Added: []domain.DependencyEdge{{Namespace: added.WithRef("default"), Constraint: added.Ref()}}, Removed: []domain.DependencyEdge{{Namespace: removed.WithRef("default"), Constraint: removed.Ref()}}},
			state:      domain.ArrowStateOutdated,
			wantMarked: &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{added}, RemovedDeps: []domain.Namespace{removed}},
			wantSynced: true,
>>>>>>> 0bde1c23
		},
		{
<<<<<<< HEAD
			name: "one more, one less: the dropped one stays until the update is done",
			given: syncing{
				diff:     models.DepDiff{Added: []domain.Namespace{redis}, Removed: []domain.Namespace{javaOld}},
				declared: []domain.Namespace{redis},
			},
			marked: []domainRuntime.DepSyncInfo{{AddedDeps: []domain.Namespace{redis}, RemovedDeps: []domain.Namespace{javaOld}}},
			log:    []string{"install " + redis.String()},
		},
		{
			name: "a service is only installed",
			given: syncing{
				diff:     models.DepDiff{Added: []domain.Namespace{redis, javaNew}},
				declared: []domain.Namespace{redis, javaNew, steam},
				plans: map[domain.Namespace]models.Plan{rollingRow: {
					{Namespace: steam, Type: domain.ServiceDep},
					{Namespace: redis, Type: domain.ServiceDep},
					{Namespace: javaNew, Type: domain.ToolDep},
				}},
			},
			marked: []domainRuntime.DepSyncInfo{{AddedDeps: []domain.Namespace{javaNew, redis}}},
			log:    []string{"install " + javaNew.String(), "install " + redis.String()},
		},
		{
			name: "what the added one needs goes first",
			given: syncing{
				diff:     models.DepDiff{Added: []domain.Namespace{redis}},
				declared: []domain.Namespace{redis},
				plans:    map[domain.Namespace]models.Plan{redis: {{Namespace: steam, Type: domain.ToolDep}}},
			},
			marked: []domainRuntime.DepSyncInfo{{AddedDeps: []domain.Namespace{redis}}},
			log:    []string{"install " + steam.String(), "install " + redis.String()},
		},
		{
			name: "an added one that is there already",
			given: syncing{
				diff:      models.DepDiff{Added: []domain.Namespace{redis}},
				declared:  []domain.Namespace{redis},
				installed: []domain.Namespace{redis},
			},
			marked: []domainRuntime.DepSyncInfo{{AddedDeps: []domain.Namespace{redis}}},
		},
		{
			name: "what an earlier update left is judged by this target",
			given: syncing{
				pending: &domainRuntime.DepSyncInfo{
					AddedDeps:   []domain.Namespace{redis, javaNew},
					RemovedDeps: []domain.Namespace{steam},
					LeftDeps:    []domain.Namespace{javaOld},
				},
				declared: []domain.Namespace{redis, steam},
			},
			marked: []domainRuntime.DepSyncInfo{{
				AddedDeps:   []domain.Namespace{redis},
				RemovedDeps: []domain.Namespace{javaOld, javaNew},
			}},
			log: []string{"install " + redis.String()},
=======
			name:       "a change that cannot be recorded fails",
			diff:       models.DepDiff{Added: []domain.DependencyEdge{{Namespace: added.WithRef("default"), Constraint: added.Ref()}}},
			markErr:    boom,
			wantMarked: &domainRuntime.DepSyncInfo{AddedDeps: []domain.Namespace{added}, RemovedDeps: []domain.Namespace{}},
			wantErr:    boom,
>>>>>>> 0bde1c23
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.given.deps().SyncTargetDeps(context.Background(), downloadjob.Job{Namespace: rollingRow}, &domain.Arrow{}, &domain.Arrow{})

			require.NoError(t, err)
			assert.Equal(t, tt.marked, tt.given.marked)
			assert.Equal(t, tt.log, tt.given.log)
		})
	}
}

func TestSyncTargetDeps_Failures(
	t *testing.T,
) {
	broken := errors.New("disk full")
	tests := []struct {
		name    string
		given   syncing
		added   domain.Namespace
		wantErr error
	}{
		{name: "what an earlier update left can't be read", given: syncing{runtimeErr: broken}, added: redis, wantErr: broken},
		{name: "the change can't be recorded", given: syncing{markErr: broken}, added: redis, wantErr: broken},
		{name: "one can't be added", given: syncing{addErr: broken}, added: redis, wantErr: broken},
		{name: "the arrow itself", added: rollingRow.BareNamespace(), wantErr: apperrors.ErrInvalidManifest},
		{
			name:    "a circle",
			given:   syncing{resolveErr: &deptree.CycleError{Path: []domain.Namespace{rollingRow, redis, rollingRow}}},
			added:   redis,
			wantErr: apperrors.ErrInvalidManifest,
		},
		{name: "a plan that can't be made", given: syncing{resolveErr: broken}, added: redis, wantErr: broken},
		{name: "what the added one needs can't be read", given: syncing{resolvedErr: broken}, added: redis, wantErr: broken},
		{name: "a state that can't be read", given: syncing{stateErr: broken}, added: redis, wantErr: broken},
		{name: "one can't be installed", given: syncing{installErr: broken}, added: redis, wantErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.given.diff.Added = []domain.Namespace{tt.added}
			tt.given.declared = []domain.Namespace{tt.added}

			err := tt.given.deps().SyncTargetDeps(context.Background(), downloadjob.Job{Namespace: rollingRow}, &domain.Arrow{}, &domain.Arrow{})

			require.ErrorIs(t, err, tt.wantErr)
		})
	}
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
