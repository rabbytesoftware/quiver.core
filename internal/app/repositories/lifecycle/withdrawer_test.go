package lifecycle_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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

func TestWithdraw_DeletesTheFilesOfAFailedJob(
	t *testing.T,
) {
	h := newLifecycle(t, &mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{})
	kept := holding.New(h.root)
	job := downloadjob.Job{ID: "a", Namespace: row, Holding: kept.Folder(row)}
	require.NoError(t, kept.Claim(job))
	require.NoError(t, h.queue.Enqueue(t.Context(), job))
	require.NoError(t, h.queue.Finish(t.Context(), "a", downloadjob.Ending{Outcome: downloadjob.StageFailed}))

	require.NoError(t, h.lc.Withdraw(t.Context(), row))

	assert.NoDirExists(t, job.Holding)
}

func TestWithdraw_FilesThatCannotBeDeleted_StopNothing(
	t *testing.T,
) {
	root := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(root, nil, 0o600))
	lc := lifecycle.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, openQueue(t), root)

	assert.NoError(t, lc.Withdraw(t.Context(), row))
}

type unreadableQueue struct {
	jobQueue
}

func (unreadableQueue) Find(
	context.Context,
	domain.Namespace,
) (downloadjob.Job, bool, error) {
	return downloadjob.Job{}, false, assert.AnError
}

func TestWithdraw_AQueueThatCannotBeRead(
	t *testing.T,
) {
	queue := unreadableQueue{jobQueue: openQueue(t)}
	lc := lifecycle.New(&mocks.MockArrow{}, &mocks.MockRuntime{}, &mocks.MockGraph{}, queue, t.TempDir())

	assert.ErrorIs(t, lc.Withdraw(t.Context(), row), assert.AnError)
}

func unreadableFor(
	reason error,
) *mocks.MockRuntime {
	return &mocks.MockRuntime{GetRuntimeFn: func(context.Context, domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
		return nil, reason
	}}
}

func TestCancel_AJobWhoseRowCannotBeRead_EndsEvenWhileItInstalls(
	t *testing.T,
) {
	tests := map[string]struct {
		readErr error
		want    downloadjob.Stage
		err     error
	}{
		"nobody can read the row":   {apperrors.ErrStateUnreadable, downloadjob.StageCancelled, nil},
		"the row can't be read yet": {assert.AnError, downloadjob.StageInstalling, apperrors.ErrDownloadAlreadyInstalling},
		"the row can be read":       {nil, downloadjob.StageInstalling, apperrors.ErrDownloadAlreadyInstalling},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			h := newLifecycle(t, &mocks.MockArrow{}, unreadableFor(tc.readErr), &mocks.MockGraph{})
			require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row}))
			h.advance(t, []downloadjob.Stage{downloadjob.StageInstalling})

			require.ErrorIs(t, h.lc.CancelJob(t.Context(), "a"), tc.err)

			queue, err := h.queue.Queue(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, queue.Jobs[0].Stage)
			require.ErrorIs(t, h.lc.CancelJob(t.Context(), "b"), apperrors.ErrDownloadNotFound)
		})
	}
}
