package jobrunner_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type busyFamily struct {
	*harness

	updating work
}

func (h *harness) enqueueUpdate(
	id string,
	ns domain.Namespace,
) {
	h.t.Helper()
	require.NoError(h.t, h.queue.Enqueue(h.t.Context(), downloadjob.Job{
		ID: id, Namespace: ns, Verb: downloadjob.VerbUpdate,
		Target: domain.Available{Ref: "v2", Commit: "c2"}, Holding: h.held.Folder(ns),
	}))
}

func updatingParent(
	t *testing.T,
) *busyFamily {
	t.Helper()
	h := newHarness(t)
	h.extends[nsOf("maps")], h.extends[nsOf("skins")] = nsOf("server"), nsOf("server")
	h.enqueueUpdate("server", nsOf("server"))
	h.start()
	h.next("fetch v2", "server").end <- nil
	return &busyFamily{harness: h, updating: h.next("install", "server")}
}

func (b *busyFamily) crowd() work {
	b.t.Helper()
	b.enqueue("maps")
	b.enqueueUpdate("skins", nsOf("skins"))
	b.enqueue("other")
	return b.next("fetch v1", "other")
}

func TestFamilies_WhoWaitsForTheParentHoldsNobodyElse(
	t *testing.T,
) {
	b := updatingParent(t)
	b.crowd().end <- nil
	b.next("install", "other").end <- nil
	b.reach("other", downloadjob.StageDone)
	waiting := map[string]downloadjob.Stage{
		"server": downloadjob.StageInstalling, "maps": downloadjob.StageQueued,
		"skins": downloadjob.StageQueued, "other": downloadjob.StageDone,
	}
	assert.Equal(t, waiting, b.stages())

	b.updating.end <- nil

	b.next("fetch v1", "maps").end <- nil
	installing := b.next("install", "maps")
	assert.Equal(t, downloadjob.StageQueued, b.stages()["skins"])
	installing.end <- nil
	b.next("fetch v2", "skins").end <- nil
	b.next("install", "skins").end <- nil
	b.reach("skins", downloadjob.StageDone)
}

func (h *harness) order() (ids []string) {
	h.t.Helper()
	queue, err := h.queue.Queue(h.t.Context())
	require.NoError(h.t, err)
	for _, job := range queue.Waiting() {
		ids = append(ids, job.ID)
	}
	return ids
}

func TestFamilies_TheOneThatDownloadsIsAtTheFront(
	t *testing.T,
) {
	b := updatingParent(t)
	other := b.crowd()
	b.queue.awaitStage(downloadjob.StageDownloading, "other")
	assert.Equal(t, []string{"other", "maps", "skins"}, b.order())

	require.NoError(t, b.queue.Move(t.Context(), "maps", 0))
	b.queue.awaitStage(downloadjob.StageDownloading, "other")
	assert.Equal(t, []string{"other", "maps", "skins"}, b.order())
	b.updating.end <- nil
	b.reach("server", downloadjob.StageDone)

	other.end <- nil
	both := b.nextTwo()
	assert.Contains(t, both, "install other")
	assert.Contains(t, both, "fetch v1 maps")
	assert.Empty(t, b.core.stopped, "the running download isn't put back")
}

func TestFamilies_ThePausedOneStaysAtTheFront(
	t *testing.T,
) {
	b := updatingParent(t)
	b.crowd()
	require.NoError(t, b.queue.Pause(t.Context(), "other"))
	assert.Equal(t, "fetch v1 other", <-b.core.stopped)

	b.updating.end <- nil
	b.reach("server", downloadjob.StageDone)
	assert.Equal(t, []string{"other", "maps", "skins"}, b.order())
	require.NoError(t, b.queue.Resume(t.Context(), "other"))

	b.next("fetch v1", "other")
}

func TestFamilies_ThePausedOneStaysAtTheFrontOverARestart(
	t *testing.T,
) {
	b := updatingParent(t)
	b.crowd()
	require.NoError(t, b.queue.Pause(t.Context(), "other"))
	assert.Equal(t, "fetch v1 other", <-b.core.stopped)
	b.updating.end <- nil
	b.reach("server", downloadjob.StageDone)
	require.NoError(t, b.runner.Stop(t.Context()))

	performers := map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: b.core, downloadjob.VerbUpdate: b.core}
	b.runner = jobrunner.New(b.queue, b.core, performers, b.held, b.turns, b.core.Lives, b.core.SettleRows, b.after)
	b.start()
	b.reach("other", downloadjob.StageQueued)
	assert.Equal(t, []string{"other", "maps", "skins"}, b.order())
	require.NoError(t, b.queue.Resume(t.Context(), "other"))

	b.next("fetch v1", "other")
}

func TestFamilies_ADownloadWhoseFamilyGetsBusyGoesOnAndWaitsThen(
	t *testing.T,
) {
	h := newHarness(t)
	h.extends[nsOf("maps")] = nsOf("server")
	h.enqueue("maps")
	h.start()
	fetching := h.next("fetch v1", "maps")
	done, _, err := h.turns.TakeToUninstall(nsOf("server"))
	require.NoError(t, err)
	h.enqueue("other")

	fetching.end <- nil

	h.next("fetch v1", "other").end <- nil
	h.next("install", "other").end <- nil
	assert.Equal(t, downloadjob.StageQueued, h.stages()["maps"])
	done()
	h.next("fetch v1", "maps").end <- nil
	h.next("install", "maps").end <- nil
}

type watchedCore struct {
	*fakeCore
	fetches chan context.Context
}

func (w *watchedCore) Fetch(
	ctx context.Context,
	order domainRuntime.RunOrder,
	report func(progress downloadjob.Progress),
) error {
	w.fetches <- ctx
	return w.fakeCore.Fetch(ctx, order, report)
}

type watchedQueue struct {
	*brittleQueue
	afterNextRead chan func()
}

func (w *watchedQueue) Queue(
	ctx context.Context,
) (downloadjob.Queue, error) {
	queue, err := w.brittleQueue.Queue(ctx)
	select {
	case act := <-w.afterNextRead:
		act()
	default:
	}
	return queue, err
}

type watchedHolding struct {
	jobrunner.Holding
	atNextSweep chan func()
}

func (w *watchedHolding) Sweep(
	queueOf func() (downloadjob.Queue, error),
) error {
	select {
	case act := <-w.atNextSweep:
		act()
	default:
	}
	return w.Holding.Sweep(queueOf)
}

func TestFamilies_ADownloadThatEndsWhileTheRunnerDecidesIsNotFetchedAgain(
	t *testing.T,
) {
	h := newHarness(t)
	h.extends[nsOf("maps")] = nsOf("server")
	core := &watchedCore{fakeCore: h.core, fetches: make(chan context.Context, 10)}
	held := &watchedHolding{Holding: h.held, atNextSweep: make(chan func(), 1)}
	performers := map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}
	h.runner = jobrunner.New(h.queue, core, performers, held, h.turns, h.core.Lives, h.core.SettleRows, h.after)
	h.enqueue("maps")
	h.start()
	fetching, ended := h.next("fetch v1", "maps"), (<-core.fetches).Done()
	done, _, err := h.turns.TakeToUninstall(nsOf("server"))
	require.NoError(t, err)
	defer done()

	held.atNextSweep <- func() {
		fetching.end <- nil
		<-ended
	}
	h.enqueue("other")

	h.next("fetch v1", "other")
}

func TestFamilies_ADownloadThatFailsWhileTheRunnerReadsTheQueueIsNotFetchedAgain(
	t *testing.T,
) {
	h := newHarness(t)
	core := &watchedCore{fakeCore: h.core, fetches: make(chan context.Context, 10)}
	queue := &watchedQueue{brittleQueue: h.queue, afterNextRead: make(chan func(), 1)}
	performers := map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}
	h.runner = jobrunner.New(queue, core, performers, h.held, h.turns, h.core.Lives, h.core.SettleRows, h.after)
	h.enqueue("maps")
	h.start()
	fetching, ended := h.next("fetch v1", "maps"), (<-core.fetches).Done()

	queue.afterNextRead <- func() {
		fetching.end <- apperrors.ErrDownloadFailed
		<-ended
	}
	h.enqueue("other")

	h.next("fetch v1", "other")
	assert.Equal(t, downloadjob.StageFailed, h.stages()["maps"])
}

func TestFamilies_OneThatGotFreeDuringAPauseIsTakenWhenItIsMovedToTheFront(
	t *testing.T,
) {
	h := newHarness(t)
	h.extends[nsOf("maps")] = nsOf("server")
	h.enqueue("maps")
	h.start()
	fetching := h.next("fetch v1", "maps")
	done, _, err := h.turns.TakeToUninstall(nsOf("server"))
	require.NoError(t, err)
	h.enqueue("other")
	fetching.end <- nil
	h.next("fetch v1", "other")
	require.NoError(t, h.queue.Pause(t.Context(), "other"))
	assert.Equal(t, "fetch v1 other", <-h.core.stopped)
	done()

	require.NoError(t, h.queue.Move(t.Context(), "maps", 0))

	h.next("fetch v1", "maps")
	assert.Equal(t, []string{"maps", "other"}, h.order())
}

func TestFamilies_WhoWaitsCanBeCancelled(
	t *testing.T,
) {
	b := updatingParent(t)
	other := b.crowd()

	require.NoError(t, b.queue.Cancel(t.Context(), "maps"))
	require.NoError(t, b.queue.Cancel(t.Context(), "skins"))
	other.end <- nil
	b.next("install", "other").end <- nil
	b.updating.end <- nil

	b.await(func(queue downloadjob.Queue) bool { return len(queue.Finished()) == len(queue.Jobs) }, "other")
	assert.Equal(t, map[string]downloadjob.Stage{
		"server": downloadjob.StageDone, "maps": downloadjob.StageCancelled,
		"skins": downloadjob.StageCancelled, "other": downloadjob.StageDone,
	}, b.stages())
	assert.Empty(t, b.core.works)
}

func TestFamilies_WhoWaitsCanBePaused(
	t *testing.T,
) {
	b := updatingParent(t)
	b.core.sizes[nsOf("maps")] = downloadjob.Size{Files: 0, Total: new(int64)}
	b.crowd().end <- nil
	b.next("install", "other").end <- nil
	b.reach("other", downloadjob.StageDone)

	require.NoError(t, b.queue.Cancel(t.Context(), "skins"))
	require.NoError(t, b.queue.Pause(t.Context(), "maps"))
	b.updating.end <- nil
	b.reach("server", downloadjob.StageDone)
	assert.Equal(t, downloadjob.StageQueued, b.stages()["maps"])
	require.NoError(t, b.queue.Resume(t.Context(), "maps"))

	b.next("install", "maps").end <- nil
	b.reach("maps", downloadjob.StageDone)
}

func TestFamilies_ARestartLetsWhoWaitsGoOn(
	t *testing.T,
) {
	h := newHarness(t)
	h.extends[nsOf("maps")] = nsOf("server")
	h.enqueueUpdate("server", nsOf("server"))
	h.enqueue("maps")
	require.NoError(t, h.queue.Advance(t.Context(), "server", downloadjob.StageInstalling))
	h.core.runtimes[nsOf("server")] = &domainRuntime.ArrowRuntime{}

	h.start()

	h.next("fetch v1", "maps").end <- nil
	h.next("install", "maps").end <- nil
	assert.Equal(t, apperrors.CodeInterrupted, h.reach("server", downloadjob.StageFailed).Ending.Code)
}

func TestFamilies_WhatARestartFoundWaitsForTheFamilyToo(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueueUpdate("server", nsOf("server"))
	require.NoError(t, h.queue.Advance(t.Context(), "server", downloadjob.StageInstalling))
	done, _, err := h.turns.TakeToUninstall(nsOf("server"))
	require.NoError(t, err)

	h.start()
	assert.Equal(t, downloadjob.StageInstalling, h.stages()["server"])
	done()

	h.reach("server", downloadjob.StageFailed)
}

func TestFamilies_AParentThatChangedIsAskedOnceMore(
	t *testing.T,
) {
	newer := domain.Available{Ref: "v2", Commit: "c2"}
	refusal := apperrors.NewExtensionNotAccepted(nsOf("maps"), nil)
	testCases := []struct {
		name     string
		verdicts []verdict
		again    string
		err      error
	}{
		{"another release fits, and its files are gone", []verdict{{target: newer, moved: true}}, "fetch v2", assert.AnError},
		{"it goes on refusing", nil, "fetch v1", refusal},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.extends[nsOf("maps")], h.core.verdicts = nsOf("server"), tc.verdicts
			h.enqueue("maps")
			h.start()

			h.next("fetch v1", "maps").end <- refusal
			h.next(tc.again, "maps").end <- tc.err

			h.reach("maps", downloadjob.StageFailed)
		})
	}
}

type unreadable struct{}

func (unreadable) Enter(
	context.Context,
	downloadjob.Job,
) (done func(), entered bool, err error) {
	return nil, false, assert.AnError
}

func (unreadable) OnFree(
	func(),
) {
}

func (unreadable) IsFree(
	context.Context,
	downloadjob.Job,
) (bool, error) {
	return false, assert.AnError
}

func TestFamilies_AFamilyThatCannotBeReadFailsTheJob(
	t *testing.T,
) {
	h := newHarness(t)
	h.runner = jobrunner.New(h.queue, h.core, map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}, h.held, unreadable{}, h.core.Lives, h.core.SettleRows, h.after)
	h.enqueue("maps")

	h.start()

	h.next("fetch v1", "maps").end <- nil
	assert.Equal(t, apperrors.CodeInternal, h.reach("maps", downloadjob.StageFailed).Ending.Code)
}

func TestFamilies_ASwitchKeepsItsTurnUntilItIsRecorded(
	t *testing.T,
) {
	for name, begin := range switchesThatWaitForTheirApp() {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.extends[nsOf("maps")] = nsOf("a")
			begin(h)
			require.Equal(t, "a", <-h.core.waits)
			h.enqueue("maps", "other")
			h.next("fetch v1", "other").end <- nil
			h.next("install", "other").end <- nil
			h.reach("other", downloadjob.StageDone)
			assert.Equal(t, downloadjob.StageQueued, h.stages()["maps"])

			close(h.core.open)

			h.next("fetch v1", "maps").end <- nil
			h.next("install", "maps").end <- nil
			h.reach("maps", downloadjob.StageDone)
			assert.Equal(t, downloadjob.StageDone, h.stages()["a"])
		})
	}
}
