package lifecycle_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestWithdraw_CancelsOnlyWhatHasNotStarted(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		moves []downloadjob.Stage
		want  downloadjob.Stage
	}{
		{"queued", nil, downloadjob.StageCancelled},
		{"downloading", []downloadjob.Stage{downloadjob.StageDownloading}, downloadjob.StageCancelled},
		{"installing", []downloadjob.Stage{downloadjob.StageInstalling}, downloadjob.StageInstalling},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newLifecycle(t, &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})
			require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
			for _, stage := range tc.moves {
				require.NoError(t, h.queue.Advance(t.Context(), "a", stage))
			}

			require.NoError(t, h.lc.Withdraw(t.Context(), row))

			queue, err := h.queue.Queue(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, queue.Jobs[0].Stage)
		})
	}
}

func TestWithdraw_WithoutAJob_HasNothingToDo(
	t *testing.T,
) {
	h := newLifecycle(t, &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})

	assert.NoError(t, h.lc.Withdraw(t.Context(), row))
}
