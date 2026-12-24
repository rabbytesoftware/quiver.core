package runtime_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestEndRuns_EndsWhatTheJobRuns(
	t *testing.T,
) {
	h := hostServer(t, &mocks.Netbridge{})
	h.be(t, domain.ArrowStateAbsent, nil)
	h.wizard.StartFn = func(
		ctx context.Context,
		_ wizard.RunRequest,
	) wizard.Execution {
		run := mocks.NewLiveExecution()
		context.AfterFunc(ctx, func() { run.End(domainRuntime.ExecutionOutcomeCancelled) })
		return run
	}
	ended, unsubscribe, err := h.repo.ListenEnded(t.Context(), gameServer)
	require.NoError(t, err)
	defer unsubscribe()
	order := installOrder(gameServer)
	order.JobID = "a"
	require.NoError(t, h.repo.BeginInstall(t.Context(), order))

	require.NoError(t, h.repo.EndRuns(t.Context(), "a"))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, (<-ended).LastReturn.Outcome)
}
