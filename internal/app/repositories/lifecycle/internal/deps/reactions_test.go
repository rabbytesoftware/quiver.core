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

			uc.onUninstallEnded(t.Context(), uninstallEnded(domainRuntime.ExecutionOutcomeSuccess))

			assert.Equal(t, []domain.Namespace{neededNoMore}, uc.withdrawn)
			assert.Equal(t, tc.want, begun)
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

func TestOnRuntimeEnded_AStopThatFailedIsNotAskedAgain(
	t *testing.T,
) {
	stopped := []domain.Namespace{}
	rt := &mocks.MockRuntime{
		ServiceRunsFn: func(context.Context) ([]domain.Namespace, error) { return []domain.Namespace{neededNoMore}, nil },
		BeginStopFn: func(
			_ context.Context,
			ns domain.Namespace,
		) error {
			stopped = append(stopped, ns)
			return nil
		},
	}

	newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).onRuntimeEnded(t.Context(), domainRuntime.ArrowRuntime{
		Ref: neededNoMore, State: domain.ArrowStateRunning,
		LastReturn: &domainRuntime.Return{Method: domain.MethodStop, Outcome: domainRuntime.ExecutionOutcomeFailed},
	})

	assert.Empty(t, stopped)
}

func TestOnRuntimeEnded_AParentWhoseStateCannotBeRead_StillNeedsItsDependency(
	t *testing.T,
) {
	var begun []domain.Namespace
	uc := unneededDependency(&begun, unneededCase{})
	uc.deps.needs.(*mocks.MockGraph).GetDependentsFn = func(
		context.Context,
		domain.Namespace,
	) ([]domain.Namespace, error) {
		return []domain.Namespace{"test/app@v1", "test/unreadable@v1"}, nil
	}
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
		"who needs it":     func(uc *harness) { uc.deps.needs.(*mocks.MockGraph).GetDependentsFn = failing[[]domain.Namespace] },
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

func (a *armedDropping) Mark(
	context.Context,
	[]domain.Namespace,
	*domain.Arrow,
) ([]domain.Namespace, error) {
	return nil, nil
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
