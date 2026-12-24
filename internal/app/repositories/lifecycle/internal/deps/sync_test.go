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

func TestLetGo_ADependencyWhoseFamilyIsBusy(
	t *testing.T,
) {
	testCases := []struct {
		name        string
		namedBefore bool
		namedLater  bool
		state       domain.ArrowState
		isNamed     func(context.Context) (bool, error)
		want        []domain.Namespace
	}{
		{"goes once its family is free", false, false, domain.ArrowStateReady, byNobodyElse, []domain.Namespace{neededNoMore}},
		{"stays when something names it meanwhile", false, true, domain.ArrowStateReady, byNobodyElse, nil},
		{"stays when something names it", true, true, domain.ArrowStateReady, byNobodyElse, nil},
		{"stays when only a manifest names it", false, false, domain.ArrowStateReady, byAManifest(nil), nil},
		{"stays when a manifest cannot be read", false, false, domain.ArrowStateReady, byAManifest(assert.AnError), nil},
		{"isn't there", false, false, domain.ArrowStateAbsent, byNobodyElse, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var gone []domain.Namespace
			uc := droppedDependency(tc.state, &gone)
			graph := uc.deps.needs.(*mocks.MockGraph)
			graph.HasDependentsFn = answeringNamed(tc.namedBefore)
			free, _, err := uc.turns.Enter(t.Context(), downloadjob.Job{ID: "u", Namespace: neededNoMore, Verb: downloadjob.VerbUpdate})
			require.NoError(t, err)

			uc.deps.LetGo(t.Context(), neededNoMore, tc.isNamed)
			require.Empty(t, gone)
			graph.HasDependentsFn = answeringNamed(tc.namedLater)
			free()

			require.NoError(t, uc.removal.Drain(t.Context()))
			assert.Equal(t, tc.want, gone)
		})
	}
}

func byAManifest(
	unread error,
) func(
	ctx context.Context,
) (bool, error) {
	return func(
		context.Context,
	) (bool, error) {
		return true, unread
	}
}

func answeringNamed(
	isNamed bool,
) func(
	ctx context.Context,
	ns domain.Namespace,
	excluded domain.Namespace,
) (bool, error) {
	return func(
		context.Context,
		domain.Namespace,
		domain.Namespace,
	) (bool, error) {
		return isNamed, nil
	}
}

func droppedDependency(
	state domain.ArrowState,
	gone *[]domain.Namespace,
) *harness {
	arrow := &mocks.MockArrow{GetFn: func(
		_ context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns}, nil
	}}
	rt := &mocks.MockRuntime{GetStateFn: always(state)}
	rt.BeginUninstallFn = func(
		_ context.Context,
		ns domain.Namespace,
		_ map[string]string,
	) error {
		*gone = append(*gone, ns)
		return nil
	}
	return newUC(arrow, rt, &mocks.MockGraph{})
}
