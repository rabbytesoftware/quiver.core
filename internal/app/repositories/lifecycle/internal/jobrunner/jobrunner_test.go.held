package jobrunner_test

import (
	"context"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestJobRunner_TheNextDownloadStartsWhileAnInstallIsStillGoing(
	t *testing.T,
) {
	h := newHarness(t)
	h.start()
	h.enqueue("a", "b")

	h.next("fetch v1", "a").end <- nil
	both := h.nextTwo()

	require.Contains(t, both, "install a")
	require.Contains(t, both, "fetch v1 b")
	assert.Equal(t, map[string]downloadjob.Stage{
		"a": downloadjob.StageInstalling, "b": downloadjob.StageDownloading,
	}, h.stages())

	both["fetch v1 b"].end <- nil
	second := h.next("install", "b")
	assert.Equal(t, map[string]downloadjob.Stage{
		"a": downloadjob.StageInstalling, "b": downloadjob.StageInstalling,
	}, h.stages(), "two arrows can be installing at once")

	second.end <- nil
	h.reach("b", downloadjob.StageDone)
	both["install a"].end <- nil
	h.reach("a", downloadjob.StageDone)
}

func TestJobRunner_AFinishedJobLeavesNoFolderAndAFailedOneDoes(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueue("a", "b")
	require.NoError(t, os.MkdirAll(h.held.Folder(nsOf("a")), 0o750))
	require.NoError(t, os.MkdirAll(h.held.Folder(nsOf("b")), 0o750))
	h.start()

	h.next("fetch v1", "a").end <- apperrors.ErrDownloadFailed
	h.next("fetch v1", "b").end <- nil
	h.next("install", "b").end <- nil
	h.reach("b", downloadjob.StageDone)
	h.enqueue("c")
	h.next("fetch v1", "c")

	assert.DirExists(t, h.held.Folder(nsOf("a")))
	assert.NoDirExists(t, h.held.Folder(nsOf("b")))
}

func TestJobRunner_StoppedBeforeItStarted_HasNothingToWaitFor(
	t *testing.T,
) {
	assert.NoError(t, newHarness(t).runner.Stop(t.Context()))
}

func TestJobRunner_StopGivesUpWithItsCaller(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.sizes[nsOf("a")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.start()
	h.enqueue("a")
	h.next("install", "a")
	gone, cancel := context.WithCancel(t.Context())
	cancel()

	err := h.runner.Stop(gone)
	if err != nil {
		require.ErrorIs(t, err, context.Canceled)
	}

	require.NoError(t, h.runner.Stop(t.Context()))
	assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages(),
		"a job stopped by the end of Core is judged at the next start")
}

type jobQueue = jobrunner.Queue

func TestJobRunner_StopGivesUpAtItsDeadline(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.sizes[nsOf("a")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.core.stuck = make(chan struct{})
	h.start()
	h.enqueue("a")
	h.next("install", "a")
	late, cancel := context.WithDeadline(t.Context(), time.Now())
	defer cancel()

	require.ErrorIs(t, h.runner.Stop(late), context.DeadlineExceeded)

	close(h.core.stuck)
	require.NoError(t, h.runner.Stop(t.Context()))
}

type deafQueue struct {
	jobQueue
	asked  chan struct{}
	answer chan struct{}
}

func (q deafQueue) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	select {
	case q.asked <- struct{}{}:
	default:
		<-q.answer
	}
	return downloadjob.Queue{}, nil
}

func TestJobRunner_StopLeavesTimeForWhatStopsAfterIt(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		queue := deafQueue{asked: make(chan struct{}, 1), answer: make(chan struct{})}
		runner := jobrunner.New(queue, nil, nil, holding.New(t.TempDir()), parentturn.New(nil, nil), nil, func(
			context.Context,
<<<<<<< HEAD
		) error {
			return nil
		}, nil)
=======
		) (hasSettled bool, err error) {
			return false, nil
		})
>>>>>>> 0bde1c23
		runner.Start(t.Context())
		synctest.Wait()
		began := time.Now()
		ctx, cancel := context.WithDeadline(t.Context(), began.Add(10*time.Second))
		defer cancel()

		err := runner.Stop(ctx)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 5*time.Second, time.Since(began))
		close(queue.answer)
		require.NoError(t, runner.Stop(t.Context()))
	})
}

func TestJobRunner_AQueueThatCannotBeRead_IsReadAgain(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueue("a", "b")
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))
	h.queue.unreadable.Store(true)

	h.start()
	require.Equal(t, []string{"read", "read"}, []string{<-h.queue.refused, <-h.queue.refused})
	h.queue.heal()
	h.endPauses()

	assert.Equal(t, "interrupted", h.reach("a", downloadjob.StageFailed).Ending.Code)
	h.next("fetch v1", "b")
}
