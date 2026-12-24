package lifecycle_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestUnfinished_AJobWhoseStepsRun_IsTheSameJob(
	t *testing.T,
) {
	testCases := []struct {
		name string
		last *domainRuntime.Return
	}{
		{"its first run", nil},
		{"after the run of another job", &domainRuntime.Return{JobID: "z", Outcome: domainRuntime.ExecutionOutcomeSuccess}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			state := &arrowState{state: domain.ArrowStateInstalling, last: tc.last}
			h := newLifecycle(t, cataloguedArrow(), runtimeIn(state), &mocks.MockGraph{})
			require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			job, queued, err := h.lc.Install(t.Context(), row, nil)

			require.NoError(t, err)
			assert.True(t, queued)
			assert.Equal(t, downloadjob.Job{ID: "a", Namespace: row, Stage: downloadjob.StageInstalling}, job)
		})
	}
}

func TestUnfinished_ARuntimeThatCannotBeRead(
	t *testing.T,
) {
	rt := runtimeIn(&arrowState{state: domain.ArrowStateInstalling})
	rt.GetRuntimeFn = func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return nil, assert.AnError
	}
	h := newLifecycle(t, cataloguedArrow(), rt, &mocks.MockGraph{})
	require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

	_, _, err := h.lc.Install(t.Context(), row, nil)
	require.ErrorIs(t, err, assert.AnError)
	require.ErrorIs(t, h.lc.Withdraw(t.Context(), row), assert.AnError)
}
