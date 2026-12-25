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
		MockLibrary: libraryNaming(o.dependents),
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

			uc.onUninstallEnded(context.Background(), domainRuntime.ArrowRuntime{Ref: rollingRow, LastReturn: uninstallEnded(domainRuntime.ExecutionOutcomeSuccess).LastReturn})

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
		change     func(arrow *mocks.MockArrow)
		want       []domain.Namespace
	}{
		{name: "nobody needs it", want: []domain.Namespace{javaOld}},
		{
			name:       "another version is needed",
			dependents: map[domain.Namespace][]domain.Namespace{javaNew: {redis}},
			want:       []domain.Namespace{javaOld},
		},
		{name: "this version is needed", dependents: map[domain.Namespace][]domain.Namespace{javaOld: {redis}}},
		{name: "a person asked for it", change: func(arrow *mocks.MockArrow) {
			arrow.GetFn = reading(&domain.Arrow{Namespace: javaOld, UserInstalled: true}, nil)
		}},
		{name: "it has no row", change: func(arrow *mocks.MockArrow) { arrow.GetFn = reading(nil, nil) }},
		{name: "its row can't be read", change: func(arrow *mocks.MockArrow) { arrow.GetFn = reading(nil, assert.AnError) }},
		{name: "the library can't be read", change: func(arrow *mocks.MockArrow) { arrow.ListFn = unreadableLibrary }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			given := orphans{catalogued: catalogued, dependents: tt.dependents, state: domain.ArrowStateReady}
			uc := given.deps(nil)
			if tt.change != nil {
				tt.change(uc.arrow.(*mocks.MockArrow))
			}

			uc.onRuntimeEnded(context.Background(), domainRuntime.ArrowRuntime{
				Ref:        javaOld,
				LastReturn: &domainRuntime.Return{Method: domain.MethodStop},
			})

			assert.Equal(t, tt.want, given.uninstalled)
		})
	}
}

func reading(
	row *domain.Arrow,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (*domain.Arrow, error) {
		return row, err
	}
}

type retiring struct {
	row      *domain.Arrow
	state    domain.ArrowState
	nameErr  error
	rowErr   error
	stateErr error
	beginErr error

	uninstalled []domain.Namespace
	stopped     []domain.Namespace
}

func (r *retiring) deps() *deps {
	arrow := &mocks.MockArrow{
		GetFn: reading(r.row, r.rowErr),
		ResolveCataloguedFn: func(_ context.Context, ns domain.Namespace) (domain.Namespace, error) {
			return ns, r.nameErr
		},
	}
	runtime := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return r.state, r.stateErr },
		BeginUninstallFn: func(_ context.Context, ns domain.Namespace, _ map[string]string) error {
			r.uninstalled = append(r.uninstalled, ns)
			return r.beginErr
		},
		BeginStopFn: func(_ context.Context, ns domain.Namespace) error {
			r.stopped = append(r.stopped, ns)
			return r.beginErr
		},
	}
	graph := &mocks.MockGraph{ResolveFn: planning(models.Plan{{Namespace: javaOld}}, nil)}
	return newUC(arrow, runtime, graph).deps
}

func TestRetireNeedsOf_WhatCannotGoYetIsSaid(
	t *testing.T,
) {
	dependency, gone := &domain.Arrow{Namespace: javaOld}, []domain.Namespace{javaOld}
	tests := []struct {
		name        string
		given       retiring
		uninstalled []domain.Namespace
		stopped     []domain.Namespace
		want        error
	}{
		{name: "installed", given: retiring{row: dependency, state: domain.ArrowStateReady}, uninstalled: gone},
		{name: "installed, with something newer known", given: retiring{row: dependency, state: domain.ArrowStateOutdated}, uninstalled: gone},
		{name: "running", given: retiring{row: dependency, state: domain.ArrowStateRunning}, stopped: gone, want: apperrors.ErrArrowRunning},
		{name: "running without Quiver", given: retiring{row: dependency, state: domain.ArrowStateDetached}, want: apperrors.ErrArrowRunning},
		{name: "still installing", given: retiring{row: dependency, state: domain.ArrowStateInstalling}, want: apperrors.ErrArrowRunning},
		{name: "being uninstalled already", given: retiring{row: dependency, state: domain.ArrowStateUninstalling}},
		{name: "not installed", given: retiring{row: dependency, state: domain.ArrowStateAbsent}},
		{name: "no row", given: retiring{rowErr: apperrors.ErrNotFound, state: domain.ArrowStateReady}},
		{name: "no name", given: retiring{nameErr: apperrors.ErrNotFound, state: domain.ArrowStateReady}},
		{name: "asked for by the person", given: retiring{row: &domain.Arrow{UserInstalled: true}, state: domain.ArrowStateReady}},
		{name: "a name that can't be read", given: retiring{nameErr: assert.AnError}, want: assert.AnError},
		{name: "a row that can't be read", given: retiring{rowErr: assert.AnError, state: domain.ArrowStateReady}, want: assert.AnError},
		{name: "a state that can't be read", given: retiring{row: dependency, stateErr: assert.AnError}, want: assert.AnError},
		{
			name:        "an uninstall that can't begin",
			given:       retiring{row: dependency, state: domain.ArrowStateReady, beginErr: assert.AnError},
			uninstalled: gone,
			want:        assert.AnError,
		},
		{
			name:    "a stop that can't begin",
			given:   retiring{row: dependency, state: domain.ArrowStateRunning, beginErr: assert.AnError},
			stopped: gone,
			want:    assert.AnError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.ErrorIs(t, tt.given.deps().RetireNeedsOf(t.Context(), rollingRow), tt.want)

			assert.Equal(t, tt.uninstalled, tt.given.uninstalled)
			assert.Equal(t, tt.stopped, tt.given.stopped)
		})
	}
}

func TestFinish_MarksTheParent(
	t *testing.T,
) {
	for _, markErr := range []error{nil, assert.AnError} {
		marked := []domain.Namespace{}
		arrow := &mocks.MockArrow{MarkUserInstalledFn: func(_ context.Context, ns domain.Namespace) error {
			marked = append(marked, ns)
			return markErr
		}}
		graph := &mocks.MockGraph{}
		graph.ParentOfFn = func(context.Context, domain.Namespace) (domain.Namespace, bool, error) { return stableRow, true, nil }

		err := newUC(arrow, &mocks.MockRuntime{}, graph).deps.Finish(t.Context(), downloadjob.Job{Namespace: rollingRow})

		require.ErrorIs(t, err, markErr)
		assert.Equal(t, []domain.Namespace{stableRow}, marked)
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
		Ref:        rollingRow,
		LastReturn: uninstallEnded(domainRuntime.ExecutionOutcomeSuccess).LastReturn,
		PendingDepSync: &domainRuntime.DepSyncInfo{
			RemovedDeps: []domain.Namespace{javaOld, redis, steam},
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
		GetFn: markedAs(false),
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

			uc.onUninstallEnded(t.Context(), domainRuntime.ArrowRuntime{Ref: "test/app@v1", LastReturn: uninstallEnded(domainRuntime.ExecutionOutcomeSuccess).LastReturn})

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
		want       []domain.Namespace
	}{
		"nothing needs it":           {domain.ArrowStateReady, nil, []domain.Namespace{neededNoMore}},
		"something installed needs":  {domain.ArrowStateReady, []domain.Namespace{user}, nil},
		"what needs it is not there": {domain.ArrowStateAbsent, []domain.Namespace{user}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			o := &orphans{
				catalogued: map[domain.Namespace]domain.Namespace{neededNoMore: neededNoMore},
				state:      tt.state,
				dependents: map[domain.Namespace][]domain.Namespace{neededNoMore: tt.dependents},
			}
			uc := o.deps(models.Plan{})

			uc.deps.TakeUnneeded(t.Context(), neededNoMore)

			assert.Equal(t, tt.want, o.uninstalled)
		})
	}
}

func uninstallEnded(
	outcome domainRuntime.ExecutionOutcome,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		State:      domain.ArrowStateReady,
		LastReturn: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: outcome},
	}
}

func TestOnRuntimeEnded_AnUninstallThatFailed_KeepsWhatTheArrowNeeds(
	t *testing.T,
) {
	for _, outcome := range []domainRuntime.ExecutionOutcome{
		domainRuntime.ExecutionOutcomeFailed,
		domainRuntime.ExecutionOutcomeCancelled,
	} {
		t.Run(string(outcome), func(
			t *testing.T,
		) {
			var begun []domain.Namespace
			uc := unneededDependency(&begun, unneededCase{})

			uc.onRuntimeEnded(t.Context(), uninstallEnded(outcome))

			assert.Empty(t, uc.withdrawn)
			assert.Empty(t, begun)
		})
	}
}

func TestOnRuntimeEnded_AParentWhoseStateCannotBeRead_StillNeedsItsDependency(
	t *testing.T,
) {
	var begun []domain.Namespace
	uc := unneededDependency(&begun, unneededCase{})
	uc.arrow.(*mocks.MockArrow).MockLibrary = neededBy("test/unreadable@v1", neededNoMore)
	uc.deps.runtime.(*mocks.MockRuntime).GetStateFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error) {
		if ns == "test/unreadable@v1" {
			return "", apperrors.ErrStateUnreadable
		}
		return domain.ArrowStateReady, nil
	}

	uc.onRuntimeEnded(t.Context(), uninstallEnded(domainRuntime.ExecutionOutcomeSuccess))

	assert.Empty(t, begun)
}

func TestOnRuntimeEnded_WhatAnArrowNeeded_IsOffItsRowOnceItIsTakenAway(
	t *testing.T,
) {
	for name, planErr := range map[string]error{"taken away": nil, "not known yet": assert.AnError} {
		t.Run(name, func(
			t *testing.T,
		) {
			taken := []domain.Namespace{}
			rt := &mocks.MockRuntime{MockResumed: mocks.MockResumed{TakeNeedsFn: listing(&taken)}}

			newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{ResolveFn: planning(nil, planErr)}).
				onRuntimeEnded(t.Context(), uninstallEnded(domainRuntime.ExecutionOutcomeSuccess))

			assert.Equal(t, planErr == nil, len(taken) == 1)
		})
	}
}

func TestOnRuntimeEnded_WhatIsNotAwayYet_StaysOnTheRow(
	t *testing.T,
) {
	tests := map[string]struct {
		state   domain.ArrowState
		refusal error
		stopped []domain.Namespace
		isTaken bool
	}{
		"its uninstall began":      {domain.ArrowStateReady, nil, nil, true},
		"its uninstall is refused": {domain.ArrowStateReady, assert.AnError, nil, false},
		"it runs, so it stops":     {domain.ArrowStateRunning, nil, []domain.Namespace{neededNoMore}, false},
		"it is stopping already":   {domain.ArrowStateStopping, nil, nil, false},
		"it is going already":      {domain.ArrowStateUninstalling, nil, nil, true},
		"it is gone already":       {domain.ArrowStateAbsent, nil, nil, true},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			var begun, stopped, taken []domain.Namespace
			uc := unneededDependency(&begun, unneededCase{refusal: tc.refusal})
			rt := uc.deps.runtime.(*mocks.MockRuntime)
			rt.GetStateFn = always(tc.state)
			rt.BeginStopFn = listing(&stopped)
			rt.TakeNeedsFn = listing(&taken)

			uc.onUninstallEnded(t.Context(), uninstallEnded(domainRuntime.ExecutionOutcomeSuccess))

			assert.Equal(t, tc.stopped, stopped)
			assert.Equal(t, tc.isTaken, len(taken) == 1)
		})
	}
}

func always(
	state domain.ArrowState,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (domain.ArrowState, error) {
		return state, nil
	}
}

func TestRetireNeedsOf_WhatCannotBeRead_IsAnError(
	t *testing.T,
) {
	tests := map[string]func(
		uc *harness,
	){
		"its row in the catalog": func(uc *harness) {
			uc.arrow.(*mocks.MockArrow).ResolveCataloguedFn = failing[domain.Namespace]
		},
		"its state":        func(uc *harness) { uc.deps.runtime.(*mocks.MockRuntime).GetStateFn = failing[domain.ArrowState] },
		"who needs it":     func(uc *harness) { uc.arrow.(*mocks.MockArrow).ListFn = unreadableLibrary },
		"who asked for it": func(uc *harness) { uc.arrow.(*mocks.MockArrow).GetFn = failing[*domain.Arrow] },
	}
	for name, hurt := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			var begun []domain.Namespace
			uc := unneededDependency(&begun, unneededCase{})
			hurt(uc)

			require.ErrorIs(t, uc.deps.RetireNeedsOf(t.Context(), "test/app@v1"), assert.AnError)

			assert.Empty(t, begun)
		})
	}
}

func failing[T any](
	context.Context,
	domain.Namespace,
) (none T, err error) {
	return none, assert.AnError
}

func listing(
	seen *[]domain.Namespace,
) func(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		*seen = append(*seen, ns)
		return assert.AnError
	}
}

func planning(
	plan models.Plan,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (models.Plan, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (models.Plan, error) {
		return plan, err
	}
}

type armedDropping struct {
	armed int
	held  []string
}

func (a *armedDropping) HoldLook() (release func()) {
	a.held = append(a.held, "held")
	return func() { a.held = append(a.held, "released") }
}

func (a *armedDropping) Arm() {
	a.armed++
}

func (a *armedDropping) MarkBrought(
	context.Context,
	domain.Namespace,
) error {
	return nil
}

func TestOnRuntimeEnded_AMarkedDependencyIsLeftToTheLook(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		method string
		marked bool
		armed  int
		begun  []domain.Namespace
	}{
		{"an uninstall of another, which leaves its family free", domain.MethodUninstall, false, 1, nil},
		{"a stop of a marked one", domain.MethodStop, true, 1, nil},
		{"a stop of another", domain.MethodStop, false, 0, []domain.Namespace{neededNoMore}},
		{"an update of a marked one", domain.MethodUpdate, true, 1, nil},
		{"an uninstall of a marked one", domain.MethodUninstall, true, 0, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var begun []domain.Namespace
			looking := &armedDropping{}
			uc := unneededDependency(&begun, unneededCase{})
			uc.deps.family.Dropping = looking
			uc.arrow.(*mocks.MockArrow).GetFn = markedAs(tc.marked)

			uc.onRuntimeEnded(t.Context(), domainRuntime.ArrowRuntime{
				Ref: neededNoMore, State: domain.ArrowStateReady,
				LastReturn: &domainRuntime.Return{Method: tc.method, Outcome: domainRuntime.ExecutionOutcomeFailed},
			})

			assert.Equal(t, tc.armed, looking.armed)
			assert.Equal(t, tc.begun, begun)
		})
	}
}

func markedAs(
	dropped bool,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return func(
		_ context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, Dropped: dropped}, nil
	}
}
