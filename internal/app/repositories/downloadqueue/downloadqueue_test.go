package downloadqueue_test

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	eventstoreSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func openAsynx(
	t *testing.T,
	folder string,
) bind.Bound[downloadjob.Queue] {
	t.Helper()
	events, err := eventstoreSqlite.NewEventStore(filepath.Join(folder, "downloads.db"))
	require.NoError(t, err)
	snapshots, err := eventstoreSqlite.NewSnapshotStore(filepath.Join(folder, "downloads_snapshots.db"))
	require.NoError(t, err)
	ax, err := bind.Build(asynx.New[downloadjob.Queue]().WithEventStore(events).WithSnapshotStore(snapshots), events, snapshots)
	require.NoError(t, err)
	t.Cleanup(func() {
		ax.Ready()
		_ = ax.Shutdown(context.Background())
		_ = events.Close()
		_ = snapshots.Close()
	})
	return ax
}

func newQueue(
	t *testing.T,
) downloadqueue.DownloadQueue {
	t.Helper()
	return openQueue(t, t.TempDir())
}

func openQueue(
	t *testing.T,
	folder string,
) downloadqueue.DownloadQueue {
	t.Helper()
	ax := openAsynx(t, folder)
	queue, err := downloadqueue.New(ax)
	require.NoError(t, err)
	ax.Ready()
	return queue
}

func job(
	id string,
) downloadjob.Job {
	return downloadjob.Job{
		ID: id, Namespace: domain.Namespace("github.com/acme/" + id + "@v1"), Verb: downloadjob.VerbInstall,
		Target: domain.Available{Ref: "v1", Commit: "c1"}, Variables: map[string]string{"TOKEN": "secret"},
	}
}

func enqueue(
	t *testing.T,
	queue downloadqueue.DownloadQueue,
	ids ...string,
) {
	t.Helper()
	for _, id := range ids {
		require.NoError(t, queue.Enqueue(t.Context(), job(id)))
	}
}

func waitingIDs(
	t *testing.T,
	queue downloadqueue.DownloadQueue,
) []string {
	t.Helper()
	current, err := queue.Queue(t.Context())
	require.NoError(t, err)
	ids := make([]string, 0, len(current.Jobs))
	for _, waiting := range current.Waiting() {
		ids = append(ids, waiting.ID)
	}
	return ids
}

func await(
	t *testing.T,
	changes <-chan downloadjob.Queue,
	matches func(queue downloadjob.Queue) bool,
) downloadjob.Queue {
	t.Helper()
	queue := <-changes
	for !matches(queue) {
		queue = <-changes
	}
	return queue
}

func TestDownloadQueue_AJobFromTheLineToItsEnd(
	t *testing.T,
) {
	queue := newQueue(t)
	empty, err := queue.Queue(t.Context())
	require.NoError(t, err)
	assert.Equal(t, downloadjob.Queue{Jobs: []downloadjob.Job{}}, empty)
	enqueue(t, queue, "a")
	require.ErrorIs(t, queue.Enqueue(t.Context(), job("a")), apperrors.ErrAlreadyExists)
	total := int64(10)

	require.NoError(t, queue.Advance(t.Context(), "a", downloadjob.StageDownloading))
	queue.Report(t.Context(), "a", downloadjob.Progress{Files: 1, Received: 4, Total: &total})
	found, ok, err := queue.Find(t.Context(), job("a").Namespace)
	require.NoError(t, err)
	assert.True(t, ok)
	want := job("a")
	want.Stage, want.Files, want.Received, want.Total = downloadjob.StageDownloading, 1, 4, &total
	assert.Equal(t, want, found)

	require.NoError(t, queue.Replan(t.Context(), "a", domain.Available{Ref: "v2", Commit: "c2"}, nil))
	queue.Report(t.Context(), "a", downloadjob.Progress{Files: 1, Received: 10, Total: &total})
	require.NoError(t, queue.Advance(t.Context(), "a", downloadjob.StageInstalling))
	require.NoError(t, queue.RecordSteps(t.Context(), "a"))
	require.NoError(t, queue.RecordFailure(t.Context(), "a", apperrors.ErrStepFailed))
	require.NoError(t, queue.Finish(t.Context(), "a", downloadjob.Ending{Outcome: downloadjob.StageDone}))

	_, ok, err = queue.Find(t.Context(), job("a").Namespace)
	require.NoError(t, err)
	assert.False(t, ok)
	ended, err := queue.Queue(t.Context())
	require.NoError(t, err)
	want.Stage, want.Received, want.Variables, want.Stepped = downloadjob.StageDone, 10, nil, true
	want.Target = domain.Available{Ref: "v2", Commit: "c2"}
	want.Reason = &downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: "step_failed", Message: "a step of the arrow failed"}
	want.Ending = &downloadjob.Ending{Outcome: downloadjob.StageDone}
	want.FinishedAt = ended.Jobs[0].FinishedAt
	assert.False(t, want.FinishedAt.IsZero())
	assert.Equal(t, downloadjob.Queue{Jobs: []downloadjob.Job{want}}, ended)

	require.NoError(t, queue.ClearFinished(t.Context()))
	cleared, err := queue.Queue(t.Context())
	require.NoError(t, err)
	assert.Empty(t, cleared.Jobs)
}

func TestDownloadQueue_PauseMoveAndCancel(
	t *testing.T,
) {
	queue := newQueue(t)
	enqueue(t, queue, "a", "b", "c")

	require.NoError(t, queue.Pause(t.Context(), "a"))
	require.ErrorIs(t, queue.Advance(t.Context(), "a", downloadjob.StageDownloading), apperrors.ErrStateViolation)
	require.ErrorIs(t, queue.Pause(t.Context(), "b"), apperrors.ErrDownloadNotFront)
	require.NoError(t, queue.Resume(t.Context(), "a"))
	require.NoError(t, queue.Move(t.Context(), "c", 0))
	assert.Equal(t, []string{"c", "a", "b"}, waitingIDs(t, queue))
	require.NoError(t, queue.Cancel(t.Context(), "a"))
	assert.Equal(t, []string{"c", "b"}, waitingIDs(t, queue))
	require.ErrorIs(t, queue.Cancel(t.Context(), "a"), apperrors.ErrDownloadFinished)
	require.ErrorIs(t, queue.Cancel(t.Context(), "gone"), apperrors.ErrDownloadNotFound)
}

func moveAll(
	t *testing.T,
	queue downloadqueue.DownloadQueue,
	ids []string,
	shift int,
) {
	t.Helper()
	for position, id := range ids {
		assert.NoError(t, queue.Move(t.Context(), id, (position+shift)%len(ids)))
	}
}

func TestDownloadQueue_ClientsMovingAtOnce_LoseNoJob(
	t *testing.T,
) {
	queue := newQueue(t)
	ids := []string{"a", "b", "c", "d", "e"}
	enqueue(t, queue, ids...)
	var clients sync.WaitGroup
	for client := range 4 {
		clients.Go(func() { moveAll(t, queue, ids, client) })
	}
	clients.Wait()

	assert.ElementsMatch(t, ids, waitingIDs(t, queue))
}

func TestDownloadQueue_OneDownloadAtATime_WhateverAsks(
	t *testing.T,
) {
	queue := newQueue(t)
	ids := []string{"a", "b", "c", "d"}
	enqueue(t, queue, ids...)
	var askers sync.WaitGroup
	for _, id := range ids {
		askers.Go(func() { _ = queue.Advance(t.Context(), id, downloadjob.StageDownloading) })
	}
	askers.Wait()

	current, err := queue.Queue(t.Context())
	require.NoError(t, err)
	downloading := slices.DeleteFunc(current.Jobs, func(job downloadjob.Job) bool {
		return job.Stage != downloadjob.StageDownloading
	})
	assert.Len(t, downloading, 1)
}

func TestDownloadQueue_TellsWhatChanged(
	t *testing.T,
) {
	ax := openAsynx(t, t.TempDir())
	queue, err := downloadqueue.New(ax)
	require.NoError(t, err)
	changes := make(chan downloadjob.Queue, 64)
	require.NoError(t, queue.OnChanged(func(_ context.Context, current downloadjob.Queue) { changes <- current }))
	ax.Ready()
	total := int64(10)

	enqueue(t, queue, "a")
	await(t, changes, func(current downloadjob.Queue) bool { return len(current.Jobs) == 1 })
	queue.Report(t.Context(), "a", downloadjob.Progress{Files: 2, Total: &total})
	sized := await(t, changes, func(current downloadjob.Queue) bool { return current.Jobs[0].Files == 2 })

	want := job("a")
	want.Stage, want.Files, want.Total = downloadjob.StageQueued, 2, &total
	assert.Equal(t, downloadjob.Queue{Jobs: []downloadjob.Job{want}}, sized)
}

func TestDownloadQueue_TellsProgressOnlyWhileItDownloads(
	t *testing.T,
) {
	settings := config.Get()
	before := settings.Config.Downloads
	settings.Config.Downloads.ProgressInterval = "1ns"
	t.Cleanup(func() { settings.Config.Downloads = before })
	queue := newQueue(t)
	var told []int64
	require.NoError(t, queue.OnProgress(func(_ context.Context, id string, progress downloadjob.Progress) {
		assert.Equal(t, "a", id)
		told = append(told, progress.Received)
	}))
	enqueue(t, queue, "a")
	report := func(received int64) {
		queue.Report(t.Context(), "a", downloadjob.Progress{Files: 1, Received: received})
	}
	reportUntilTold := func(received int64) {
		for before := len(told); len(told) == before; {
			report(received)
		}
	}

	report(1)
	require.NoError(t, queue.Advance(t.Context(), "a", downloadjob.StageDownloading))
	reportUntilTold(2)
	require.NoError(t, queue.Pause(t.Context(), "a"))
	report(3)
	require.NoError(t, queue.Resume(t.Context(), "a"))
	reportUntilTold(4)

	assert.Equal(t, []int64{2, 4}, told)
}

type handClock struct {
	at   time.Time
	ring func()
}

func (c *handClock) now() time.Time {
	return c.at
}

func (c *handClock) alarm(
	_ time.Duration,
	ring func(),
) (cancel func() bool) {
	c.ring = ring
	return func() bool { return true }
}

func TestDownloadQueue_ADownloadThatStalls_HasNoSpeedAndNoTimeLeft(
	t *testing.T,
) {
	clock := &handClock{at: time.Date(2026, 12, 24, 17, 45, 0, 0, time.UTC)}
	ax := openAsynx(t, t.TempDir())
	queue, err := downloadqueue.New(ax, downloadqueue.WithClock(clock.now, clock.alarm))
	require.NoError(t, err)
	ax.Ready()
	told := []downloadjob.Progress{}
	require.NoError(t, queue.OnProgress(func(
		_ context.Context,
		_ string,
		progress downloadjob.Progress,
	) {
		told = append(told, progress)
	}))
	enqueue(t, queue, "a")
	require.NoError(t, queue.Advance(t.Context(), "a", downloadjob.StageDownloading))
	total := int64(1000)
	queue.Report(t.Context(), "a", downloadjob.Progress{Files: 1, Received: 100, Total: &total})
	clock.at = clock.at.Add(time.Second)
	queue.Report(t.Context(), "a", downloadjob.Progress{Files: 1, Received: 200, Total: &total})

	clock.ring()
	require.Len(t, told, 1, "bytes came just now")
	clock.at = clock.at.Add(3 * time.Second)
	clock.ring()
	clock.ring()

	assert.Equal(t, []downloadjob.Progress{
		{Files: 1, Received: 200, Total: &total, Rate: 100, ETASeconds: new(int64(8))},
		{Files: 1, Received: 200, Total: &total},
	}, told)
	require.NoError(t, queue.Shutdown(t.Context()))
}

func TestDownloadQueue_OpenedAgain_KeepsTheLine(
	t *testing.T,
) {
	folder := t.TempDir()
	before := openQueue(t, folder)
	enqueue(t, before, "a", "b")
	require.NoError(t, before.Move(t.Context(), "b", 0))
	require.NoError(t, before.Shutdown(t.Context()))

	assert.Equal(t, []string{"b", "a"}, waitingIDs(t, openQueue(t, folder)))
}

func TestDownloadQueue_ALostRaceIsSentAgain(
	t *testing.T,
) {
	broken := &mocks.Asynx{Asynx: openAsynx(t, t.TempDir()), Conflicts: 7}
	queue, err := downloadqueue.New(broken)
	require.NoError(t, err)

	enqueue(t, queue, "a")

	assert.Equal(t, 8, broken.Sent)
	assert.Equal(t, []string{"a"}, waitingIDs(t, queue))
	stopped, stop := context.WithCancel(t.Context())
	stop()
	broken.Conflicts = 100
	require.ErrorIs(t, queue.Enqueue(stopped, job("b")), eventstoreSqlite.ErrVersionConflict)
	assert.Equal(t, 9, broken.Sent)
}

func TestDownloadQueue_AQueueThatNeverAccepts_IsGivenUp(
	t *testing.T,
) {
	const attempts = 100
	broken := &mocks.Asynx{Asynx: openAsynx(t, t.TempDir()), Conflicts: attempts + 1}
	queue, err := downloadqueue.New(broken)
	require.NoError(t, err)

	require.ErrorIs(t, queue.Enqueue(t.Context(), job("a")), eventstoreSqlite.ErrVersionConflict)

	assert.Equal(t, attempts, broken.Sent)
}

func TestDownloadQueue_AFactCarriesOnlyItsChange(
	t *testing.T,
) {
	folder := t.TempDir()
	queue := openQueue(t, folder)
	for _, id := range []string{"ended-1", "ended-2", "ended-3", "last"} {
		enqueue(t, queue, id)
		require.NoError(t, queue.Finish(t.Context(), id, downloadjob.Ending{Outcome: downloadjob.StageDone}))
	}

	facts := storedFacts(t, folder)

	last := string(facts[len(facts)-1])
	assert.Contains(t, last, "last")
	assert.NotContains(t, last, "ended-")
}

func storedFacts(
	t *testing.T,
	folder string,
) [][]byte {
	t.Helper()
	events, err := eventstoreSqlite.NewEventStore(filepath.Join(folder, "downloads.db"))
	require.NoError(t, err)
	facts, err := events.ReadFrom(t.Context(), "events:local", 0)
	require.NoError(t, err)
	require.NoError(t, events.Close())
	return facts
}

func TestDownloadQueue_UnreadableQueue(
	t *testing.T,
) {
	broken := &mocks.Asynx{Asynx: openAsynx(t, t.TempDir()), GetErr: assert.AnError}
	queue, err := downloadqueue.New(broken)
	require.NoError(t, err)
	require.NoError(t, queue.OnChanged(func(context.Context, downloadjob.Queue) { t.Error("nothing to tell") }))

	_, err = queue.Queue(t.Context())
	require.ErrorIs(t, err, assert.AnError)
	_, _, err = queue.Find(t.Context(), job("a").Namespace)
	require.ErrorIs(t, err, assert.AnError)
	require.ErrorIs(t, queue.Advance(t.Context(), "a", downloadjob.StageDownloading), assert.AnError)
	require.ErrorIs(t, queue.Finish(t.Context(), "a", downloadjob.Ending{}), assert.AnError)
	require.ErrorIs(t, queue.Cancel(t.Context(), "a"), assert.AnError)
	queue.Report(t.Context(), "a", downloadjob.Progress{Files: 1})
}

func TestDownloadQueue_AReportThatComesAfterTheEnd_IsNotTaken(
	t *testing.T,
) {
	clock := &handClock{at: time.Date(2026, 12, 24, 19, 0, 0, 0, time.UTC)}
	ax := openAsynx(t, t.TempDir())
	queue, err := downloadqueue.New(ax, downloadqueue.WithClock(clock.now, clock.alarm))
	require.NoError(t, err)
	ax.Ready()
	told := []string{}
	require.NoError(t, queue.OnProgress(func(
		_ context.Context,
		id string,
		_ downloadjob.Progress,
	) {
		told = append(told, id)
	}))
	enqueue(t, queue, "a")
	require.NoError(t, queue.Advance(t.Context(), "a", downloadjob.StageDownloading))
	queue.Report(t.Context(), "a", downloadjob.Progress{Files: 1, Received: 100})
	require.NoError(t, queue.Cancel(t.Context(), "a"))

	for _, id := range []string{"a", "never there"} {
		queue.Report(t.Context(), id, downloadjob.Progress{Files: 1, Received: 200})
		clock.at = clock.at.Add(time.Second)
		queue.Report(t.Context(), id, downloadjob.Progress{Files: 1, Received: 300})
	}
	clock.at = clock.at.Add(time.Minute)
	clock.ring()

	assert.Empty(t, told)
	require.NoError(t, queue.Shutdown(t.Context()))
	queue.Report(t.Context(), "a", downloadjob.Progress{Files: 1, Received: 400})
}
