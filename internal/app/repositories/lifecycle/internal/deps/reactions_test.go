package deps

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
