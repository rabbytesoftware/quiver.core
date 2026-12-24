package jobrunner_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestSizing_AWaitingJobShowsItsSizeWhileAnotherDownloads(
	t *testing.T,
) {
	h := newHarness(t)
	h.start()
	h.enqueue("a", "b")
	h.next("fetch v1", "a")

	sized := h.await(func(queue downloadjob.Queue) bool {
		job, _ := queue.Find("b")
		return job.Total != nil
	}, "b")

	assert.Equal(t, downloadjob.StageQueued, sized.Stage)
	assert.Equal(t, 1, sized.Files)
	assert.Equal(t, fileSize, *sized.Total)
}

func TestSizing_NothingToFetch_DoesNotWaitForAPauseNorItsTurn(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.sizes[nsOf("b")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.start()
	h.enqueue("a")
	h.next("fetch v1", "a")
	require.NoError(t, h.queue.Pause(t.Context(), "a"))

	h.enqueue("b")
	h.next("install", "b").end <- nil

	h.reach("b", downloadjob.StageDone)
	assert.Equal(t, downloadjob.StageDownloading, h.stages()["a"])
}

func TestSizing_NoJobWaitsBehindTheSizesOfAnother(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.holdSize = true
	h.core.sizes[nsOf("b")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.start()
	h.enqueue("a", "b")
	asked := h.nextTwo()
	require.Contains(t, asked, "size a")

	asked["size b"].end <- nil

	h.next("install", "b").end <- nil
	h.reach("b", downloadjob.StageDone)
	assert.Equal(t, downloadjob.StageQueued, h.stages()["a"])
}

func TestSizing_NothingToFetch_IsJudgedBeforeItsSteps(
	t *testing.T,
) {
	moved := verdict{target: domain.Available{Ref: "v2", Commit: "c2"}, moved: true}
	h := newHarness(t)
	h.core.verdicts = []verdict{moved}
	h.core.sizes[nsOf("a")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.start()

	h.enqueue("a")

	h.next("install", "a").end <- nil
	assert.Equal(t, moved.target, h.reach("a", downloadjob.StageDone).Target)
}

func TestSizing_AJobThatIsCancelledIsNoLongerAsked(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.holdSize = true
	h.start()
	h.enqueue("a")
	h.next("size", "a")

	require.NoError(t, h.queue.Cancel(t.Context(), "a"))

	assert.Equal(t, "size a", <-h.core.stopped)
}

func TestSizing_AServerThatDoesNotAnswer_LeavesTheAnswerToTheDownload(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.sizeErr[nsOf("a")] = apperrors.ErrDownloadFailed
	h.start()
	h.enqueue("a")

	h.next("fetch v1", "a").end <- nil
	h.next("install", "a").end <- nil

	assert.Nil(t, h.reach("a", downloadjob.StageDone).Total)
}

func TestSizing_AJobThatCannotBeReadAgainFails(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.orderErr = apperrors.ErrFetchFailed
	h.start()
	h.enqueue("a")

	assert.Equal(t, "fetch_failed", h.reach("a", downloadjob.StageFailed).Ending.Code)
}
