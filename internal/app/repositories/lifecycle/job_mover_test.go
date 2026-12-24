package lifecycle_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	queuemocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func answering(
	isFree bool,
	err error,
) lifecycle.IsFreeFn {
	return func(
		context.Context,
		downloadjob.Job,
	) (bool, error) {
		return isFree, err
	}
}

func queueOf(
	t *testing.T,
	downloading string,
	ids ...string,
) *queuemocks.StoredQueue {
	t.Helper()
	queue, err := queuemocks.OpenQueue(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, queue.Close(context.Background())) })
	for _, id := range ids {
		job := downloadjob.Job{ID: id, Namespace: domain.Namespace("github.com/acme/" + id + "@v1"), Verb: downloadjob.VerbInstall}
		require.NoError(t, queue.Enqueue(t.Context(), job))
	}
	require.NoError(t, queue.Advance(t.Context(), downloading, downloadjob.StageDownloading))
	return queue
}

func paused(
	t *testing.T,
	queue *queuemocks.StoredQueue,
	id string,
) *queuemocks.StoredQueue {
	t.Helper()
	require.NoError(t, queue.Pause(t.Context(), id))
	return queue
}

func waitingOf(
	t *testing.T,
	queue *queuemocks.StoredQueue,
) (ids []string, isPaused bool) {
	t.Helper()
	stored, err := queue.Queue(t.Context())
	require.NoError(t, err)
	for _, job := range stored.Waiting() {
		ids = append(ids, job.ID)
	}
	return ids, stored.Paused
}

func TestMoveJob(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		queue      *queuemocks.StoredQueue
		isFree     bool
		id         string
		position   int
		want       []string
		wantPaused bool
	}{
		{"one that may go on", queueOf(t, "a", "a", "b", "c"), true, "c", 0, []string{"c", "a", "b"}, false},
		{"one that waits goes behind the running one", queueOf(t, "a", "a", "b", "c"), false, "c", 0, []string{"a", "c", "b"}, false},
		{"one that waits ends no pause", paused(t, queueOf(t, "a", "a", "b", "c"), "a"), false, "c", 0, []string{"a", "c", "b"}, true},
		{"one that may go on ends it", paused(t, queueOf(t, "a", "a", "b", "c"), "a"), true, "c", 0, []string{"c", "a", "b"}, false},
		{"the paused one waits itself", paused(t, queueOf(t, "a", "a", "b"), "a"), false, "a", 0, []string{"a", "b"}, true},
		{"another place", queueOf(t, "a", "a", "b", "c"), false, "b", 2, []string{"a", "c", "b"}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			moving := lifecycle.NewJobMover(tc.queue, answering(tc.isFree, nil))

			require.NoError(t, moving.MoveJob(t.Context(), tc.id, tc.position))

			ids, isPaused := waitingOf(t, tc.queue)
			assert.Equal(t, tc.want, ids)
			assert.Equal(t, tc.wantPaused, isPaused)
		})
	}
}

func TestMoveJob_AFamilyThatCannotBeRead(
	t *testing.T,
) {
	moving := lifecycle.NewJobMover(queueOf(t, "a", "a", "b"), answering(false, assert.AnError))

	assert.ErrorIs(t, moving.MoveJob(t.Context(), "b", 0), assert.AnError)
}
