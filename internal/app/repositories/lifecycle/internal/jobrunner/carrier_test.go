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
	require.Equal(t, "finish a", <-h.queue.refused)
	h.runner.Wake()
	require.Equal(t, "finish a", <-h.queue.refused)
	assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages())
	h.queue.heal()
	h.runner.Wake()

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
	require.Equal(t, "installing a", <-h.queue.refused)
	h.runner.Wake()
	require.Equal(t, "installing a", <-h.queue.refused)
	assert.Empty(t, h.core.works, "neither fetched again nor carried out")
	h.queue.heal()
	h.runner.Wake()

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
	h.runner = jobrunner.New(queue, h.core, map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}, h.held)
	h.core.sizes[nsOf("a")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.enqueue("a")
	h.start()

	require.ErrorIs(t, <-refused, context.Canceled)
	require.NoError(t, h.runner.Stop(t.Context()))

	assert.Empty(t, h.core.works)
	assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages())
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
	assert.Equal(t, []string{"b"}, h.core.restored)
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
	h.reach("a", downloadjob.StageInstalling)
	h.core.heal()
	h.runner.Wake()

	h.reach("a", downloadjob.StageCancelled)
}
