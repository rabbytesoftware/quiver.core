package lifecycle_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (h *harness) advance(
	t *testing.T,
	stages []downloadjob.Stage,
) {
	t.Helper()
	for _, stage := range stages {
		require.NoError(t, h.queue.Advance(t.Context(), "a", stage))
	}
}

func TestWithdraw_CancelsOnlyWhatHasNotStarted(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		moves []downloadjob.Stage
		want  downloadjob.Stage
		err   error
	}{
		{"queued", nil, downloadjob.StageCancelled, nil},
		{"downloading", []downloadjob.Stage{downloadjob.StageDownloading}, downloadjob.StageCancelled, nil},
		{
			"installing",
			[]downloadjob.Stage{downloadjob.StageInstalling},
			downloadjob.StageInstalling, apperrors.ErrDownloadAlreadyInstalling,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newLifecycle(t, &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})
			require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
			h.advance(t, tc.moves)

			require.ErrorIs(t, h.lc.Withdraw(t.Context(), row), tc.err)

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
