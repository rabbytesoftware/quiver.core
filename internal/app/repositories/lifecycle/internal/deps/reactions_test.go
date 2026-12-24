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
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	declaredCommitDep   = domain.Namespace("github.com/user/dep@ABCDEF1")
	cataloguedCommitDep = domain.Namespace("github.com/user/dep@abcdef1")
)

type orphans struct {
	catalogued  map[domain.Namespace]domain.Namespace
	state       domain.ArrowState
	dependents  map[domain.Namespace][]domain.Namespace
	uninstalled []domain.Namespace
}

func (o *orphans) deps(
	plan models.Plan,
) *harness {
	arrow := &mocks.MockArrow{
		ResolveCataloguedFn: func(_ context.Context, declared domain.Namespace) (domain.Namespace, error) {
			row, isKnown := o.catalogued[declared]
			if !isKnown {
				return "", apperrors.ErrNotFound
			}
			return row, nil
		},
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns}, nil
		},
	}
	runtime := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return o.state, nil },
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			o.uninstalled = append(o.uninstalled, ns)
			return nil
		},
	}
	graph := &mocks.MockGraph{
		ResolveFn: func(context.Context, domain.Namespace) (models.Plan, error) { return plan, nil },
		GetDependentsFn: func(_ context.Context, ns domain.Namespace) ([]domain.Namespace, error) {
			return o.dependents[ns], nil
		},
	}
	return newUC(arrow, runtime, graph)
}

func TestRuntimeOnUninstallEnded_JudgesTheRowTheNameMeans(
	t *testing.T,
) {
	tests := []struct {
		name     string
		given    orphans
		declared domain.Namespace
		want     []domain.Namespace
	}{
		{
			name: "a commit in another case",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{declaredCommitDep: cataloguedCommitDep},
				dependents: map[domain.Namespace][]domain.Namespace{cataloguedCommitDep: {rollingRow}},
			},
			declared: declaredCommitDep,
			want:     []domain.Namespace{cataloguedCommitDep},
		},
		{
			name: "another version is needed",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{javaOld: javaOld},
				dependents: map[domain.Namespace][]domain.Namespace{javaNew: {redis}},
			},
			declared: javaOld,
			want:     []domain.Namespace{javaOld},
		},
		{
			name: "this version is needed",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{javaOld: javaOld},
				dependents: map[domain.Namespace][]domain.Namespace{javaOld: {rollingRow, redis}},
			},
			declared: javaOld,
		},
		{
			name: "named without a version, another arrow uses the same one",
			given: orphans{
				catalogued: map[domain.Namespace]domain.Namespace{javaOld.BareNamespace(): javaNew},
				dependents: map[domain.Namespace][]domain.Namespace{javaNew: {redis}},
			},
			declared: javaOld.BareNamespace(),
		},
		{name: "no row", declared: javaOld},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.given.state = domain.ArrowStateReady
			uc := tt.given.deps(models.Plan{{Namespace: tt.declared, Type: domain.ToolDep}})

			uc.onUninstallEnded(context.Background(), domainRuntime.ArrowRuntime{Ref: rollingRow})

			assert.Equal(t, tt.want, tt.given.uninstalled)
		})
	}
}

func TestRuntimeOnStopEnded_UninstallsADependencyNobodyNeeds(
	t *testing.T,
) {
	catalogued := map[domain.Namespace]domain.Namespace{javaOld: javaOld}
	tests := []struct {
		name       string
		dependents map[domain.Namespace][]domain.Namespace
		want       []domain.Namespace
	}{
		{name: "nobody needs it", want: []domain.Namespace{javaOld}},
		{
			name:       "another version is needed",
			dependents: map[domain.Namespace][]domain.Namespace{javaNew: {redis}},
			want:       []domain.Namespace{javaOld},
		},
		{name: "this version is needed", dependents: map[domain.Namespace][]domain.Namespace{javaOld: {redis}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			given := orphans{catalogued: catalogued, dependents: tt.dependents, state: domain.ArrowStateReady}

			given.deps(nil).onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
				Ref:        javaOld,
				LastReturn: &domainRuntime.Return{Method: domain.MethodStop},
			})

			assert.Equal(t, tt.want, given.uninstalled)
		})
	}
}

func TestRuntimeOnUninstallEnded_TakesWhatAnUpdateLeftToo(
	t *testing.T,
) {
	given := orphans{
		catalogued: map[domain.Namespace]domain.Namespace{javaOld: javaOld, javaNew: javaNew, redis: redis, steam: steam},
		dependents: map[domain.Namespace][]domain.Namespace{steam: {stableRow}},
		state:      domain.ArrowStateReady,
	}
	uc := given.deps(models.Plan{{Namespace: redis, Type: domain.ToolDep}})

	uc.onUninstallEnded(context.Background(), domainRuntime.ArrowRuntime{
		Ref: rollingRow,
		PendingDepSync: &domainRuntime.DepSyncInfo{
			RemovedDeps: []domain.Namespace{redis, steam},
			LeftDeps:    []domain.Namespace{javaOld},
			KeptDeps:    []domain.Namespace{javaNew},
		},
	})

	assert.Equal(t, []domain.Namespace{javaOld, javaNew, redis}, given.uninstalled)
}

const neededNoMore = domain.Namespace("test/dep@v1")

type unneededCase struct {
	name        string
	refusal     error
	withdrawErr error
	want        []domain.Namespace
}

func unneededDependency(
	begun *[]domain.Namespace,
	tc unneededCase,
) *harness {
	rt := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return domain.ArrowStateReady, nil },
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			*begun = append(*begun, ns)
			return tc.refusal
		},
	}
	g := &mocks.MockGraph{
		ResolveFn: func(context.Context, domain.Namespace) (models.Plan, error) {
			return models.Plan{{Namespace: neededNoMore, Type: domain.ToolDep}}, nil
		},
	}
	a := &mocks.MockArrow{
		GetFn: func(context.Context, domain.Namespace) (*domain.Arrow, error) { return &domain.Arrow{}, nil },
	}
	uc := newUC(a, rt, g)
	uc.withdrawErr = tc.withdrawErr
	return uc
}

func TestUninstallUnneeded_WithdrawsTheJobFirst(
	t *testing.T,
) {
	testCases := []unneededCase{
		{"uninstalled", nil, nil, []domain.Namespace{neededNoMore}},
		{"refused", assert.AnError, nil, []domain.Namespace{neededNoMore}},
		{"its job is installing already", nil, assert.AnError, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var begun []domain.Namespace
			uc := unneededDependency(&begun, tc)

			uc.onUninstallEnded(t.Context(), domainRuntime.ArrowRuntime{Ref: "test/app@v1"})

			assert.Equal(t, []domain.Namespace{neededNoMore}, uc.withdrawn)
			assert.Equal(t, tc.want, begun)
		})
	}
}

type uninstallCase struct {
	name        string
	refusal     error
	withdrawErr error
	want        error
	withdrawn   []domain.Namespace
	begun       []domain.Namespace
}

func TestUninstall_WithdrawsTheJobOnlyWhenItCanBegin(
	t *testing.T,
) {
	asked := []domain.Namespace{neededNoMore}
	refused, installing := errors.New("refused"), errors.New("installing already")
	testCases := []uninstallCase{
		{name: "it can begin", withdrawn: asked, begun: asked},
		{name: "it is refused", refusal: refused, want: refused},
		{name: "the job is installing already", withdrawErr: installing, want: installing, withdrawn: asked},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkUninstall(t, tc) })
	}
}

func checkUninstall(
	t *testing.T,
	tc uninstallCase,
) {
	var begun []domain.Namespace
	rt := &mocks.MockRuntime{
		PrepareFn: func(_ context.Context, order domainRuntime.RunOrder) error {
			assert.Equal(t, domainRuntime.RunOrder{Namespace: neededNoMore, Method: domain.MethodUninstall}, order)
			return tc.refusal
		},
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			begun = append(begun, ns)
			return nil
		},
	}
	uc := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{})
	uc.withdrawErr = tc.withdrawErr

	err := uc.Uninstall(t.Context(), neededNoMore, nil)

	require.ErrorIs(t, err, tc.want)
	assert.Equal(t, tc.withdrawn, uc.withdrawn)
	assert.Equal(t, tc.begun, begun)
}

func TestOnRuntimeEnded_StopsTheServicesNothingNeeds(
	t *testing.T,
) {
	var stopped []domain.Namespace
	rt := &mocks.MockRuntime{
		ServiceRunsFn: func(context.Context) ([]domain.Namespace, error) { return []domain.Namespace{neededNoMore}, nil },
		BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
			stopped = append(stopped, ns)
			return nil
		},
	}

	newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).onRuntimeEnded(t.Context(), domainRuntime.ArrowRuntime{Ref: rollingRow})

	assert.Equal(t, []domain.Namespace{neededNoMore}, stopped)
}

func TestOnRuntimeEnded_AStopThatFailedStopsNothingMore(
	t *testing.T,
) {
	rt := &mocks.MockRuntime{
		ServiceRunsFn: func(context.Context) ([]domain.Namespace, error) {
			return []domain.Namespace{neededNoMore}, nil
		},
		BeginStopFn: func(
			context.Context,
			domain.Namespace,
		) error {
			assert.Fail(t, "a service was stopped")
			return nil
		},
	}

	newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).onRuntimeEnded(t.Context(), domainRuntime.ArrowRuntime{
		Ref:        neededNoMore,
		State:      domain.ArrowStateRunning,
		LastReturn: &domainRuntime.Return{Method: domain.MethodStop, Outcome: domainRuntime.ExecutionOutcomeFailed},
	})
}

func TestTakeUnneeded(
	t *testing.T,
) {
	const user = domain.Namespace("test/app@v1")
	for name, tt := range map[string]struct {
		state      domain.ArrowState
		dependents []domain.Namespace
		isNeeded   bool
		want       []domain.Namespace
	}{
		"nothing needs it":           {domain.ArrowStateReady, nil, false, []domain.Namespace{neededNoMore}},
		"something installed needs":  {domain.ArrowStateReady, []domain.Namespace{user}, true, nil},
		"what needs it is not there": {domain.ArrowStateAbsent, []domain.Namespace{user}, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			o := &orphans{
				catalogued: map[domain.Namespace]domain.Namespace{neededNoMore: neededNoMore},
				state:      tt.state,
				dependents: map[domain.Namespace][]domain.Namespace{neededNoMore: tt.dependents},
			}
			uc := o.deps(models.Plan{})

			isNeeded, err := uc.deps.HasInstalledDependent(t.Context(), neededNoMore)
			uc.deps.TakeUnneeded(t.Context(), neededNoMore)

			require.NoError(t, err)
			assert.Equal(t, tt.isNeeded, isNeeded)
			assert.Equal(t, tt.want, o.uninstalled)
		})
	}
}
