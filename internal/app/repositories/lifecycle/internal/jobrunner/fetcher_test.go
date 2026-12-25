package jobrunner_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const fileURL = "https://acme.test/app.zip"

func TestFetcher_AMoveStopsTheCurrentDownload(
	t *testing.T,
) {
	h := newHarness(t)
	h.start()
	h.enqueue("a", "b")
	h.next("fetch v1", "a")

	require.NoError(t, h.queue.Move(t.Context(), "b", 0))

	second := h.next("fetch v1", "b")
	assert.Equal(t, map[string]downloadjob.Stage{
		"a": downloadjob.StageQueued, "b": downloadjob.StageDownloading,
	}, h.stages())
	second.end <- nil
	both := h.nextTwo()
	assert.Contains(t, both, "fetch v1 a", "the one it replaced continues afterwards")
}

func TestFetcher_APauseHoldsTheQueueUntilItIsResumed(
	t *testing.T,
) {
	h := newHarness(t)
	h.start()
	h.enqueue("a", "b")
	h.next("fetch v1", "a")

	require.NoError(t, h.queue.Pause(t.Context(), "a"))
	require.Equal(t, "fetch v1 a", <-h.core.stopped)
	require.NoError(t, h.queue.Resume(t.Context(), "a"))
	h.next("fetch v1", "a")
	require.NoError(t, h.queue.Pause(t.Context(), "a"))
	require.NoError(t, h.queue.Move(t.Context(), "b", 0))

	h.next("fetch v1", "b")
	assert.Equal(t, map[string]downloadjob.Stage{
		"a": downloadjob.StageQueued, "b": downloadjob.StageDownloading,
	}, h.stages())
}

func TestFetcher_ACancelStartsTheNextOne(
	t *testing.T,
) {
	h := newHarness(t)
	h.start()
	h.enqueue("a", "b")
	h.next("fetch v1", "a")

	require.NoError(t, h.queue.Cancel(t.Context(), "a"))

	h.next("fetch v1", "b")
	assert.Equal(t, map[string]downloadjob.Stage{
		"a": downloadjob.StageCancelled, "b": downloadjob.StageDownloading,
	}, h.stages())
}

type lateStopCase struct {
	name string
	stop func(h *harness) error
}

func TestFetcher_AStopThatMeetsTheEndOfTheDownload(
	t *testing.T,
) {
	testCases := []lateStopCase{
		{"pause", func(h *harness) error { return h.queue.Pause(h.t.Context(), "a") }},
		{"cancel", func(h *harness) error { return h.queue.Cancel(h.t.Context(), "a") }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkLateStop(t, tc) })
	}
}

func checkLateStop(
	t *testing.T,
	tc lateStopCase,
) {
	h := newHarness(t)
	h.start()
	h.enqueue("a")
	h.next("fetch v1", "a").end <- nil

	refused := tc.stop(h)
	if refused != nil {
		require.Error(t, refused)
		h.next("install", "a")
		assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages())
		return
	}

	require.NoError(t, h.runner.Stop(t.Context()))
	assert.Empty(t, h.core.works, "a stop that was accepted keeps the steps from running")
}

func TestFetcher_AVersionThatMovedIsPlannedOnceMore(
	t *testing.T,
) {
	moved := verdict{target: domain.Available{Ref: "v2", Commit: "c2"}, moved: true}
	again := verdict{target: domain.Available{Ref: "v3", Commit: "c3"}, moved: true}
	h := newHarness(t)
	h.core.verdicts = []verdict{moved, again}
	h.start()
	h.enqueue("a")

	h.next("fetch v1", "a").end <- nil
	h.next("fetch v2", "a").end <- nil

	failed := h.reach("a", downloadjob.StageFailed)
	assert.Equal(t, moved.target, failed.Target)
	assert.Equal(t, &downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: "release_moved", Message: "the version changed while it was downloaded",
	}, failed.Ending)
}

func TestFetcher_AFileThatFailsItsChecksumIsPlannedOnceMore(
	t *testing.T,
) {
	mismatch := apperrors.NewFileError(apperrors.ErrChecksumMismatch, fileURL, apperrors.ErrChecksumMismatch)
	h := newHarness(t)
	h.start()
	h.enqueue("a")

	h.next("fetch v1", "a").end <- mismatch
	h.next("fetch v1", "a").end <- mismatch

	failed := h.reach("a", downloadjob.StageFailed)
	assert.Equal(t, "checksum_mismatch", failed.Ending.Code)
	assert.Equal(t, map[string]any{"url": fileURL}, failed.Ending.Detail)
	assert.Equal(t, []string{"a"}, h.core.refresh)
}

func TestFetcher_WhatEndsTheJobAsFailed(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrange func(core *fakeCore)
		fetched error
		code    string
	}{
		{"the network", func(*fakeCore) {}, apperrors.ErrDownloadFailed, "download_failed"},
		{"a version that cannot be judged", func(core *fakeCore) {
			core.verdicts = []verdict{{err: apperrors.ErrReleaseMoved}}
		}, nil, "release_moved"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			tc.arrange(h.core)
			h.start()
			h.enqueue("a")

			h.next("fetch v1", "a").end <- tc.fetched

			assert.Equal(t, tc.code, h.reach("a", downloadjob.StageFailed).Ending.Code)
		})
	}
}

func TestFetcher_AnEndThatCannotBeWritten_IsNotFetchedAgain(
	t *testing.T,
) {
	h := newHarness(t)
	h.start()
	h.enqueue("a")
	fetched := h.next("fetch v1", "a")
	h.queue.unwritable.Store(true)

	fetched.end <- apperrors.ErrDownloadFailed
	for range 5 {
		require.Equal(t, "finish a", h.refusal())
	}
	h.queue.heal()
	h.endPauses()

	assert.Equal(t, "download_failed", h.reach("a", downloadjob.StageFailed).Ending.Code)
	assert.Empty(t, h.core.works)
}

func TestFetcher_AMismatchOfAVersionThatMoved_IsFetchedOnceAtTheNewOne(
	t *testing.T,
) {
	moved := verdict{target: domain.Available{Ref: "v2", Commit: "c2"}, moved: true}
	h := newHarness(t)
	h.core.verdicts = []verdict{moved}
	h.start()
	h.enqueue("a")

	h.next("fetch v1", "a").end <- apperrors.NewFileError(apperrors.ErrChecksumMismatch, fileURL, apperrors.ErrChecksumMismatch)
	h.next("fetch v2", "a").end <- nil
	h.next("install", "a").end <- nil

	assert.Equal(t, moved.target, h.reach("a", downloadjob.StageDone).Target)
	assert.Empty(t, h.core.refresh, "what moved is planned again, not read again")
}

func TestFetcher_AFolderThatCannotBeMade_FailsTheJob(
	t *testing.T,
) {
	h := newHarness(t)
	require.NoError(t, os.WriteFile(filepath.Dir(h.held.Folder(nsOf("a"))), nil, 0o600))
	h.start()

	h.enqueue("a")

	assert.Equal(t, "download_failed", h.reach("a", downloadjob.StageFailed).Ending.Code)
	assert.Empty(t, h.core.works)
}

func TestFetcher_AJobThatFailedSinceTheQueueWasRead_IsNotFetchedAgain(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueue("a")
	h.start()
	failing := h.next("fetch v1", "a")
	read := h.queue.slowDown()
	h.runner.Wake()
	<-read.taken

	failing.end <- apperrors.ErrDownloadFailed
	h.reach("a", downloadjob.StageFailed)
	close(read.letOn)
	h.enqueue("b")

	h.next("fetch v1", "b")
}

func TestFetcher_AJobThatWasReplannedSinceTheQueueWasRead_IsFetchedAtItsNewTarget(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.verdicts = []verdict{{target: domain.Available{Ref: "v2", Commit: "c2"}, moved: true}}
	h.enqueue("a")
	h.start()
	moving := h.next("fetch v1", "a")
	read := h.queue.slowDown()
	h.runner.Wake()
	<-read.taken

	moving.end <- apperrors.ErrChecksumMismatch
	h.await(func(queue downloadjob.Queue) bool { return queue.Jobs[0].Target.Ref == "v2" }, "a")
	close(read.letOn)

	h.next("fetch v2", "a")
}

func TestFetcher_ARefreshThatFails_EndsTheJobThoughTheLoopIsAwake(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		h := newHarness(t)
		h.core.onRefresh = func(context.Context) error { return apperrors.ErrFetchFailed }
		h.queue.onFinish = func() {
			h.runner.Wake()
			synctest.Wait()
		}
		h.start()
		h.enqueue("a")
		fetched := h.next("fetch v1", "a")
		h.core.nothingLeftToFetch("a")

		fetched.end <- apperrors.ErrChecksumMismatch

		assert.Equal(t, "fetch_failed", h.reach("a", downloadjob.StageFailed).Ending.Code)
		synctest.Wait()
		assert.Empty(t, h.core.works, "no step begins beside the failure")
	})
}

func TestFetcher_ARefreshThatAPauseCutOff_IsMadeAgain(
	t *testing.T,
) {
	h := newHarness(t)
	refreshes := make(chan string, 3)
	h.core.onRefresh = func(
		ctx context.Context,
	) error {
		refreshes <- "began"
		if len(h.core.refreshedOnes()) > 1 {
			return nil
		}
		<-ctx.Done()
		refreshes <- "cut off"
		return ctx.Err()
	}
	h.start()
	h.enqueue("a")

	h.next("fetch v1", "a").end <- apperrors.ErrChecksumMismatch
	assert.Equal(t, "began", <-refreshes)
	h.core.grow("a")
	require.NoError(t, h.queue.Pause(t.Context(), "a"))
	assert.Equal(t, "cut off", <-refreshes)
	require.NoError(t, h.queue.Resume(t.Context(), "a"))
	again := h.next("fetch v1", "a")
	assert.Equal(t, 2*fileSize, *h.awaitTotal("a").Total, "its sizes were asked again")
	again.end <- apperrors.ErrChecksumMismatch
	assert.Equal(t, "began", <-refreshes)
	h.next("fetch v1", "a").end <- nil
	h.next("install", "a").end <- nil

	assert.Equal(t, downloadjob.StageDone, h.reach("a", downloadjob.StageDone).Stage)
}
