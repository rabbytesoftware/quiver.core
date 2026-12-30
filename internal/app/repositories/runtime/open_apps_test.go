package runtime_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestLookForApps_AnOpenAppIsFollowedAndNeverStarted(
	t *testing.T,
) {
	resumed, looked := make(chan wizardPkg.RunRequest, 1), false
	wizard := &mocks.Wizard{
		StartFn: func(context.Context, wizardPkg.RunRequest) wizardPkg.Execution {
			assert.Fail(t, "the app was started")
			return mocks.NewDoneExecution(domainRuntime.ExecutionOutcomeFailed)
		},
		ResumeFn: func(_ context.Context, request wizardPkg.RunRequest) wizardPkg.Execution {
			resumed <- request
			return mocks.NewDoneExecution(domainRuntime.ExecutionOutcomeUnknown)
		},
		LookForAppsFn: func(context.Context) { looked = true },
	}
	repository := newPlanningRuntime(t, func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return plannedArrow(ns), nil
	}, wizard)
	require.NoError(t, repository.MarkReady(t.Context(), testNs()))
	ended, leave, err := repository.ListenEnded(t.Context(), testNs())
	require.NoError(t, err)
	defer leave()

	repository.Start(t.Context())
	repository.LookForApps(t.Context())
	wizard.Library.RecordOpened(t.Context(), testNs(), "/folder", wizardPkg.Program{PID: 7, StartedAt: "then"})

	assert.True(t, looked)
	request := <-resumed
	assert.Equal(t, 7, request.PID)
	assert.Equal(t, "then", request.StartedAt)
	closed := <-ended
	assert.Equal(t, domain.ArrowStateReady, closed.State)
	assert.Equal(t, domain.MethodExecute, closed.LastReturn.Method)
}
