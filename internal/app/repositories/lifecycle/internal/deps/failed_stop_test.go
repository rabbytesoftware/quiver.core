package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func givenBackByAFailedStop() domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:        "test/app@v1",
		State:      domain.ArrowStateRunning,
		LastReturn: &domainRuntime.Return{Method: domain.MethodStop, Outcome: domainRuntime.ExecutionOutcomeFailed},
	}
}

func TestStopIfRunning_TheStopFailed_RefusesTheUpdate(
	t *testing.T,
) {
	ended := make(chan domainRuntime.ArrowRuntime, 1)
	ended <- givenBackByAFailedStop()
	rt := &mocks.MockRuntime{
		GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) {
			return domain.ArrowStateRunning, nil
		},
		ListenEndedFn: func(context.Context, domain.Namespace) (<-chan domainRuntime.ArrowRuntime, func(), error) {
			return ended, func() {}, nil
		},
	}

	err := newUC(&mocks.MockArrow{}, rt, &mocks.MockGraph{}).deps.StopIfRunning(context.Background(), "test/app@v1")

	require.ErrorIs(t, err, apperrors.ErrStateViolation)
}

func TestOnRuntimeEnded_TheStopFailed_UninstallsNothing(
	t *testing.T,
) {
	uninstalled := false
	arrow := &mocks.MockArrow{GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns}, nil
	}}
	rt := &mocks.MockRuntime{BeginUninstallFn: func(context.Context, domain.Namespace, map[string]string) error {
		uninstalled = true
		return nil
	}}

	newUC(arrow, rt, &mocks.MockGraph{}).onRuntimeEnded(context.Background(), givenBackByAFailedStop())

	assert.False(t, uninstalled)
}
