package jobrunner_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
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
	h.runner = jobrunner.New(queue, h.core, map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}, h.held, h.turns)
	h.core.sizes[nsOf("a")] = downloadjob.Size{Files: 0, Total: new(int64)}
	h.enqueue("a")
	h.start()

	require.ErrorIs(t, <-refused, context.Canceled)
	require.NoError(t, h.runner.Stop(t.Context()))

	assert.Empty(t, h.core.works)
	assert.Equal(t, map[string]downloadjob.Stage{"a": downloadjob.StageInstalling}, h.stages())
}
