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

func installing(
	t *testing.T,
) (*harness, work) {
	t.Helper()
	h := newHarness(t)
	h.start()
	h.enqueue("a")
	h.next("fetch v1", "a").end <- nil
	return h, h.next("install", "a")
}

func TestCarrier_StepsThatFailedFailTheJob(
	t *testing.T,
) {
	h, steps := installing(t)

	steps.end <- apperrors.ErrStepFailed

	assert.Equal(t, &downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: "step_failed", Message: "a step of the arrow failed",
	}, h.reach("a", downloadjob.StageFailed).Ending)
}

func TestCarrier_AnAbandonedArrowLeavesItsJobInterrupted(
	t *testing.T,
) {
	h, _ := installing(t)

	h.runner.Abandon(nsOf("other"))
	h.runner.Abandon(nsOf("a"))

	assert.Equal(t, "interrupted", h.reach("a", downloadjob.StageFailed).Ending.Code)
}

func TestCarrier_AJobIsPutAwayOnlyWhenItsEndIsWritten(
	t *testing.T,
) {
	h, steps := installing(t)
	h.queue.unwritable.Store(true)

	steps.end <- nil
	require.Equal(t, "finish a", h.refusal())
	require.Equal(t, "finish a", h.refusal())
	assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages())
	h.queue.heal()
	h.endPauses()

	assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, h.reach("a", downloadjob.StageDone).Ending)
	assert.Empty(t, h.core.works, "the steps ran once")
}

func TestCarrier_StepsWaitForTheStageThatCouldNotBeWritten(
	t *testing.T,
) {
	h := newHarness(t)
	h.start()
	h.enqueue("a")
	fetched := h.next("fetch v1", "a")
	h.queue.unwritable.Store(true)

	fetched.end <- nil
	require.Equal(t, "installing a", h.refusal())
	require.Equal(t, "installing a", h.refusal())
	assert.Empty(t, h.core.works, "neither fetched again nor carried out")
	h.queue.heal()
	h.endPauses()

	h.next("install", "a")
}

type stoppingQueue struct {
	jobQueue
	beforeSteps func()
}

func (q stoppingQueue) Advance(
	ctx context.Context,
	id string,
	stage downloadjob.Stage,
) error {
	if stage == downloadjob.StageInstalling {
		q.beforeSteps()
	}
	return q.jobQueue.Advance(ctx, id, stage)
}

func TestCarrier_AStopJustBeforeTheSteps_LeavesNobodyWaiting(
	t *testing.T,
) {
	h := newHarness(t)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	refused := make(chan error, 1)
	queue := stoppingQueue{jobQueue: h.queue, beforeSteps: func() { refused <- h.runner.Stop(gone) }}
<<<<<<< HEAD
	h.runner = jobrunner.New(queue, h.core, map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}, h.held, h.core.Lives, h.core.SettleRows, h.after)
=======
	h.runner = jobrunner.New(queue, h.core, map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}, h.held, h.turns, h.core.Lives, h.core.SettleRows)
>>>>>>> 0bde1c23
	h.core.sizes[nsOf("a")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.enqueue("a")
	h.start()

	require.ErrorIs(t, <-refused, context.Canceled)
	require.NoError(t, h.runner.Stop(t.Context()))

	assert.Empty(t, h.core.works)
	assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages())
}

func newSharingHarness(
	t *testing.T,
) *harness {
	t.Helper()
	h := newHarness(t)
	library := []domain.Namespace{nsOf("library")}
	h.core.needs = map[domain.Namespace][]domain.Namespace{nsOf("a"): library, nsOf("b"): library}
	return h
}

func (h *harness) installFirst() work {
	h.t.Helper()
	h.next("fetch needed", "a").end <- nil
	h.next("fetch v1", "a").end <- nil
	return h.next("install", "a")
}

func (h *harness) installFirstAndFetchSecond() work {
	h.t.Helper()
	h.next("fetch needed", "a").end <- nil
	h.next("fetch v1", "a").end <- nil
	both := h.nextTwo()
	require.Contains(h.t, both, "install a")
	require.Contains(h.t, both, "fetch v1 b")
	both["fetch v1 b"].end <- nil
	return both["install a"]
}

func TestCarrier_WhatAJobStillHasToInstall_IsLeftToIt(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ends func(h *harness, first work)
	}{
		{"it is installed", func(h *harness, _ work) { h.core.ended <- domainRuntime.ArrowRuntime{} }},
		{"its job failed", func(_ *harness, first work) { first.end <- assert.AnError }},
		{"its job was abandoned", func(h *harness, _ work) { h.runner.Abandon(nsOf("a")) }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSharingHarness(t)
			h.enqueue("a", "b")
			h.start()
			first := h.installFirstAndFetchSecond()

			require.Equal(t, nsOf("library"), <-h.core.listened)
			assert.Empty(t, h.core.works, "its steps wait")
			tc.ends(h, first)
			h.next("install", "b").end <- nil
			h.reach("b", downloadjob.StageDone)
		})
	}
}

func TestCarrier_WhatWasInstalledMeanwhile_IsNotWaitedFor(
	t *testing.T,
) {
	h := newSharingHarness(t)
	h.core.runtimes[nsOf("library")] = &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}
	h.enqueue("a", "b")
	h.start()
	h.installFirstAndFetchSecond()

	h.next("install", "b")
}

func TestCarrier_WhatCannotBeFollowed_FailsTheJob(
	t *testing.T,
) {
	testCases := []struct {
		name string
		hurt func(core *fakeCore)
	}{
		{"its end", func(core *fakeCore) { core.lisErr = assert.AnError }},
		{"its state", func(core *fakeCore) { core.readErr = assert.AnError }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSharingHarness(t)
			tc.hurt(h.core)
			h.enqueue("a", "b")
			h.start()
			h.installFirstAndFetchSecond()

			assert.Equal(t, "internal", h.reach("b", downloadjob.StageFailed).Ending.Code)
		})
	}
}

func TestCarrier_AJobThatIsStopped_WaitsForNobody(
	t *testing.T,
) {
	h := newSharingHarness(t)
	h.enqueue("a", "b")
	h.start()
	h.installFirstAndFetchSecond()
	<-h.core.listened

	require.NoError(t, h.runner.Stop(t.Context()))

	assert.Equal(t, downloadjob.StageInstalling, h.stages()["b"])
}

func TestCarrier_NothingOfItsOwnToFetch_ShowsNothingToFetch(
	t *testing.T,
) {
	h := newSharingHarness(t)
	h.core.sizes[nsOf("b")] = downloadjob.Size{Total: new(int64)}
	h.enqueue("a")
	h.start()
	h.installFirst()

	h.enqueue("b")

	job := h.reach("b", downloadjob.StageInstalling)
	assert.Zero(t, job.Files)
}

func TestCancel_ASwitchThatWaitsForAnotherInstall_EndsAtOnce(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.needs = map[domain.Namespace][]domain.Namespace{nsOf("b"): {nsOf("a")}}
	h.enqueue("a")
	h.enqueueSwitch("b")
	h.start()
	h.next("fetch v1", "a").end <- nil
	installing := h.next("install", "a")
	h.next("fetch v2", "b").end <- nil
	require.Equal(t, nsOf("a"), <-h.core.listened)

	assert.True(t, h.runner.Cancel("b"))

	h.reach("b", downloadjob.StageCancelled)
	assert.Equal(t, []domain.Namespace{nsOf("b")}, h.core.restoredOnes())
	assert.False(t, h.runner.Cancel("a"), "an install can't be ended")
	assert.False(t, h.runner.Cancel("unknown"))
	installing.end <- nil
	h.reach("a", downloadjob.StageDone)
}

func TestCarrier_ACancelledSwitch_IsRestoredUntilItWorks(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueueSwitch("a")
	h.start()
	h.next("fetch v2", "a").end <- nil
	steps := h.next("install", "a")
	assert.False(t, h.runner.Cancel("a"), "its steps run")
	h.core.mu.Lock()
	h.core.restErr = assert.AnError
	h.core.mu.Unlock()

	steps.end <- downloadjob.ErrCancelled
	tryAgain := <-h.pauses
	h.core.heal()
	tryAgain()

	h.reach("a", downloadjob.StageCancelled)
}
