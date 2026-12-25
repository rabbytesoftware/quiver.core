package jobrunner_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func succeeded(
	jobID string,
) *domainRuntime.ArrowRuntime {
	return &domainRuntime.ArrowRuntime{
		LastJobReturn: &domainRuntime.Return{JobID: jobID, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	}
}

func TestRecovery_ADownloadContinuesAtTheFront(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueue("a", "b")
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageDownloading))

	h.start()

	h.next("fetch v1", "a")
	assert.Equal(t, map[string]downloadjob.Stage{
		"a": downloadjob.StageDownloading, "b": downloadjob.StageQueued,
	}, h.stages())
}

func TestRecovery_AnInstallIsJudgedByTheArrowsLastRun(
	t *testing.T,
) {
	interrupted := &downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: "interrupted", Message: "quiver stopped while the steps ran",
	}
	done := &downloadjob.Ending{Outcome: downloadjob.StageDone}
	ended := func(jobID string, outcome domainRuntime.ExecutionOutcome) *domainRuntime.ArrowRuntime {
		return &domainRuntime.ArrowRuntime{LastJobReturn: &domainRuntime.Return{JobID: jobID, Outcome: outcome}}
	}
	testCases := []struct {
		name string
		last *domainRuntime.ArrowRuntime
		want *downloadjob.Ending
	}{
		{"its own run, ended well", ended("a", domainRuntime.ExecutionOutcomeSuccess), done},
		{"its own run, ended badly", ended("a", domainRuntime.ExecutionOutcomeFailed), interrupted},
		{"the run of another job", ended("z", domainRuntime.ExecutionOutcomeSuccess), interrupted},
		{"no run", &domainRuntime.ArrowRuntime{}, interrupted},
		{"no runtime", nil, interrupted},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.core.runtimes[nsOf("a")] = tc.last
			h.enqueue("a")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()

			queue, err := h.queue.Queue(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, queue.Jobs[0].Ending)
		})
	}
}

func TestRecovery_WhatCannotBeJudgedYet_DoesNotKeepTheRestWaiting(
	t *testing.T,
) {
	testCases := []struct {
		name string
		hurt func(h *harness)
		want downloadjob.Stage
	}{
		{"the runs cannot be listed", func(
			h *harness,
		) {
			h.core.listErr = assert.AnError
		}, downloadjob.StageDone},
		{"the runtime cannot be read", func(h *harness) { h.core.readErr = assert.AnError }, downloadjob.StageDone},
		{"the row cannot be written", func(h *harness) { h.core.recErr = assert.AnError }, downloadjob.StageDone},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			tc.hurt(h)
			h.core.runtimes[nsOf("a")] = succeeded("a")
			h.enqueue("a", "b")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()
			h.next("fetch v1", "b")
			h.core.heal()
			h.endPauses()

			assert.Equal(t, tc.want, h.reach("a", tc.want).Stage)
		})
	}
}

func TestRecovery_ARunThatWasCutOff_IsRestoredBeforeItsJobIsOver(
	t *testing.T,
) {
	for name, restErr := range map[string]error{"restored": nil, "an arrow that is gone": apperrors.ErrNotFound} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.core.restErr = restErr
			h.enqueue("a")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()

			assert.Equal(t, "interrupted", h.reach("a", downloadjob.StageFailed).Ending.Code)
			assert.Equal(t, []domain.Namespace{nsOf("a")}, h.core.restored)
		})
	}
}

func TestRecovery_WhatCannotBeRestoredYet_IsRestoredLater(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.restErr = assert.AnError
	h.enqueue("a")
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

	h.start()
	require.Equal(t, downloadjob.StageInstalling, h.stages()["a"])
	h.core.heal()
	h.endPauses()

	assert.Equal(t, "interrupted", h.reach("a", downloadjob.StageFailed).Ending.Code)
}

func TestRecovery_WhatAnEarlierJobCouldNotRestore_IsTriedAtTheNextStart(
	t *testing.T,
) {
	for name, restErr := range map[string]error{"restored": nil, "still not": assert.AnError} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.core.restErr = restErr
			h.keepInstalled("gone", "a", "b")
			h.enqueue("a", "b")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))
			h.core.runtimes[nsOf("a")] = succeeded("a")

			h.start()

			h.next("fetch v1", "b")
			assert.ElementsMatch(t, []domain.Namespace{nsOf("gone"), nsOf("b")}, h.core.restored)
		})
	}
}

func TestRecovery_AnEndThatCannotBeWritten_IsWrittenLater(
	t *testing.T,
) {
	h := newHarness(t)
	h.enqueue("a")
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))
	h.queue.unwritable.Store(true)

	h.start()
	require.Equal(t, "finish a", <-h.queue.refused)
	h.queue.heal()
	h.endPauses()

	assert.Equal(t, "interrupted", h.reach("a", downloadjob.StageFailed).Ending.Code)
}

func TestRecovery_ARunThatSucceeded_IsRecordedBeforeItsJobIsDone(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		recErr error
		want   *downloadjob.Ending
	}{
		{"recorded", nil, &downloadjob.Ending{Outcome: downloadjob.StageDone}},
		{"an arrow that is gone", apperrors.ErrNotFound, &downloadjob.Ending{
			Outcome: downloadjob.StageFailed, Code: "not_found", Message: "not found",
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.core.recErr = tc.recErr
			h.core.runtimes[nsOf("a")] = succeeded("a")
			h.enqueue("a")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()

			assert.Equal(t, tc.want, h.reach("a", tc.want.Outcome).Ending)
			assert.Equal(t, []string{"a"}, h.core.recorded)
		})
	}
}

type arrivingCore struct {
	*fakeCore
	hasArrived bool
}

func (a arrivingCore) HasArrived(
	context.Context,
	downloadjob.Job,
) (bool, error) {
	return a.hasArrived, nil
}

func TestRecovery_ARunThatWasCutOff_IsJudgedByItsRowOnceCoreAnswers(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		hasArrived bool
		want       downloadjob.Stage
		recorded   []string
		restored   []domain.Namespace
	}{
		{name: "the row is at the target", hasArrived: true, want: downloadjob.StageDone, recorded: []string{"a"}, restored: []domain.Namespace{nsOf("a")}},
		{name: "the row is where it was", want: downloadjob.StageFailed, restored: []domain.Namespace{nsOf("a"), nsOf("a")}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			h := newHarness(t)
			performers := map[downloadjob.Verb]jobrunner.Performer{
				downloadjob.VerbInstall: arrivingCore{fakeCore: h.core, hasArrived: tc.hasArrived},
			}
			h.runner = jobrunner.New(h.queue, h.core, performers, h.held, h.core.Lives, h.core.SettleRows, h.after)
			h.enqueue("a", "b")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()
			h.next("fetch v1", "b")
			assert.Equal(t, downloadjob.StageInstalling, h.stages()["a"])
			assert.Equal(t, []domain.Namespace{nsOf("a")}, h.core.restoredOnes(), "what is installed is back before Core answers")
			h.runner.GoOn()

			assert.Equal(t, tc.want, h.reach("a", tc.want).Stage)
			assert.Equal(t, tc.recorded, h.core.recorded)
			assert.Equal(t, tc.restored, h.core.restoredOnes())
		})
	}
}

type laterVersionQueue struct {
	jobQueue
}

func (q laterVersionQueue) Queue(
	ctx context.Context,
) (downloadjob.Queue, error) {
	queue, err := q.jobQueue.Queue(ctx)
	for i, job := range queue.Jobs {
		if job.ID == "stage" && !job.Stage.Finished() {
			queue.Jobs[i].Stage = "unpacking"
		}
	}
	return queue, err
}

func TestRecovery_AJobOfALaterVersion_FailsAloneAndQuietly(
	t *testing.T,
) {
	h := newHarness(t)
	performers := map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: h.core}
<<<<<<< HEAD
	h.runner = jobrunner.New(laterVersionQueue{jobQueue: h.queue}, h.core, performers, h.held, h.core.Lives, h.core.SettleRows, h.after)
=======
	h.runner = jobrunner.New(laterVersionQueue{jobQueue: h.queue}, h.core, performers, h.held, h.turns, h.core.Lives, h.core.SettleRows)
>>>>>>> 0bde1c23
	h.enqueue("stage", "known")
	require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "verb", Namespace: nsOf("verb"), Verb: "teleport"}))

	h.start()

	h.next("fetch v1", "known")
	assert.Equal(t, map[string]downloadjob.Stage{
		"stage": downloadjob.StageFailed, "verb": downloadjob.StageFailed, "known": downloadjob.StageDownloading,
	}, h.stages())
}

type plainPerformer struct {
	jobrunner.Performer
}

func TestRecovery_AVerbWithNothingToRecord_IsDoneWithItsRun(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.runtimes[nsOf("a")] = succeeded("a")
	performers := map[downloadjob.Verb]jobrunner.Performer{downloadjob.VerbInstall: plainPerformer{Performer: h.core}}
<<<<<<< HEAD
	h.runner = jobrunner.New(h.queue, h.core, performers, h.held, h.core.Lives, h.core.SettleRows, h.after)
=======
	h.runner = jobrunner.New(h.queue, h.core, performers, h.held, h.turns, h.core.Lives, h.core.SettleRows)
>>>>>>> 0bde1c23
	h.enqueue("a")
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

	h.start()

	assert.Equal(t, &downloadjob.Ending{Outcome: downloadjob.StageDone}, h.reach("a", downloadjob.StageDone).Ending)
	assert.Empty(t, h.core.recorded)
}

func stillUpdatingFor(
	jobID string,
) *domainRuntime.ArrowRuntime {
	return &domainRuntime.ArrowRuntime{State: domain.ArrowStateUpdating, Execution: &domainRuntime.Execution{JobID: jobID}}
}

func TestRecovery_AStepThatStillLives_KeepsItsJobUntilItHasEnded(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		after *domainRuntime.ArrowRuntime
		wakes func(h *harness)
	}{
		{"it was ended", &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, func(h *harness) { h.runner.Wake() }},
		{"its arrow was reset", nil, func(h *harness) { h.runner.Abandon(nsOf("a")) }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.core.becomes(nsOf("a"), stillUpdatingFor("a"))
			h.enqueue("a", "b")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()
			h.next("fetch v1", "b")
			assert.Equal(t, downloadjob.StageInstalling, h.stages()["a"])
			assert.Empty(t, h.core.restoredOnes())
			h.core.becomes(nsOf("a"), tc.after)
			tc.wakes(h)

			assert.Equal(t, "interrupted", h.reach("a", downloadjob.StageFailed).Ending.Code)
			assert.Equal(t, []domain.Namespace{nsOf("a")}, h.core.restoredOnes())
		})
	}
}

func TestRecovery_AStepOfADependencyStillLives_KeepsTheJobUntilItHasEnded(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.becomes(nsOf("library"), &domainRuntime.ArrowRuntime{
		State: domain.ArrowStateInstalling, Execution: &domainRuntime.Execution{JobID: "a"},
	})
	h.enqueue("a", "b")
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

	h.start()
	h.next("fetch v1", "b")
	assert.Equal(t, downloadjob.StageInstalling, h.stages()["a"])
	assert.Empty(t, h.core.restoredOnes())
	h.core.becomes(nsOf("library"), &domainRuntime.ArrowRuntime{State: domain.ArrowStateAbsent})
	h.runner.Wake()

	assert.Equal(t, "interrupted", h.reach("a", downloadjob.StageFailed).Ending.Code)
	assert.Equal(t, []domain.Namespace{nsOf("a")}, h.core.restoredOnes())
}

func TestRecovery_WhatIsLeftToRestore_WaitsUntilNoStepChangesItsArrow(
	t *testing.T,
) {
	for _, state := range []domain.ArrowState{domain.ArrowStateUpdating, domain.ArrowStateUninstalling} {
		t.Run(string(state), func(
			t *testing.T,
		) {
			h := newHarness(t)
			h.core.holdSize = true
			h.keepInstalled("gone")
			h.core.becomes(nsOf("gone"), &domainRuntime.ArrowRuntime{
				State: state, Execution: &domainRuntime.Execution{JobID: "an earlier job"},
			})

			h.start()
			h.enqueue("a")
			h.next("size", "a")
			require.Empty(t, h.core.restoredOnes())
			h.core.becomes(nsOf("gone"), &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady})
			h.enqueue("b")

			assert.Equal(t, nsOf("gone"), <-h.core.restores)
		})
	}
}

func TestRecovery_AStateNobodyCanRead_EndsTheJobAndRestoresAnyway(
	t *testing.T,
) {
	for name, restErr := range map[string]error{"restored": nil, "its badge can't be written": assert.AnError} {
		t.Run(name, func(
			t *testing.T,
		) {
			h := newHarness(t)
			h.core.listErr = apperrors.NewAffectedArrows(apperrors.ErrStateUnreadable, []domain.Namespace{nsOf("a")})
			h.core.restErr = restErr
			h.enqueue("a")
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()

			assert.Equal(t, &downloadjob.Ending{
				Outcome: downloadjob.StageFailed,
				Code:    apperrors.CodeStateUnreadable,
				Message: apperrors.ErrStateUnreadable.Error(),
				Detail:  map[string]any{"namespaces": []any{nsOf("a").String()}},
			}, h.reach("a", downloadjob.StageFailed).Ending)
			assert.Equal(t, []domain.Namespace{nsOf("a")}, h.core.restoredOnes())
		})
	}
}

func TestRecovery_WhatIsLeftToRestore_IsRestoredThoughItsStateCannotBeRead(
	t *testing.T,
) {
	h := newHarness(t)
	h.keepInstalled("gone")
	h.core.readErr = apperrors.ErrStateUnreadable

	h.start()

	assert.Equal(t, []domain.Namespace{nsOf("gone")}, h.core.restoredOnes())
}

func TestRecovery_RowsThatAreNotSettledYet_AreLookedAtAtEachWakeAndHoldNoOther(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.rowErr = assert.AnError
	h.core.becomes(nsOf("a"), stillUpdatingFor("a"))
	h.enqueue("a", "b")
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

	h.start()
	h.next("fetch v1", "b")
	h.core.heal()
	h.core.becomes(nsOf("a"), succeeded("a"))
	h.runner.Wake()

	assert.Equal(t, downloadjob.StageDone, h.reach("a", downloadjob.StageDone).Stage)
	assert.Positive(t, h.core.settledTimes())
}

func TestRecovery_ARunThatWentThrough_IsDoneWhateverElseCannotBeRead(
	t *testing.T,
) {
	unreadable := func(ns string) error {
		return apperrors.NewAffectedArrows(apperrors.ErrStateUnreadable, []domain.Namespace{nsOf(ns)})
	}
	startedSince, stillRunning := succeeded("a"), succeeded("a")
	startedSince.Execution = &domainRuntime.Execution{ID: "start"}
	stoppedSince := succeeded("a")
	stoppedSince.LastReturn = &domainRuntime.Return{Method: domain.MethodExecute, Outcome: domainRuntime.ExecutionOutcomeFailed}
	stillRunning.Execution = &domainRuntime.Execution{ID: "next", JobID: "a"}
	tests := map[string]struct {
		verb     downloadjob.Verb
		row      *domainRuntime.ArrowRuntime
		beside   error
		want     downloadjob.Stage
		restored int
	}{
		"an install, a need can't be read":     {downloadjob.VerbInstall, succeeded("a"), unreadable("library"), downloadjob.StageDone, 0},
		"an install, a stranger can't be read": {downloadjob.VerbInstall, succeeded("a"), unreadable("stranger"), downloadjob.StageDone, 0},
		"an update, a need can't be read":      {downloadjob.VerbUpdate, succeeded("a"), unreadable("library"), downloadjob.StageDone, 0},
		"an update, a stranger can't be read":  {downloadjob.VerbUpdate, succeeded("a"), unreadable("stranger"), downloadjob.StageDone, 0},
		"an update that was another job's":     {downloadjob.VerbUpdate, succeeded("z"), unreadable("library"), downloadjob.StageFailed, 1},
		"an update that was started since":     {downloadjob.VerbUpdate, startedSince, unreadable("library"), downloadjob.StageDone, 0},
		"an update that ran and ended since":   {downloadjob.VerbUpdate, stoppedSince, nil, downloadjob.StageDone, 0},
		"an update while a run is on its row":  {downloadjob.VerbUpdate, stillRunning, unreadable("library"), downloadjob.StageFailed, 1},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			h := newHarness(t)
			h.core.runtimes[nsOf("a")] = tc.row
			h.core.listErr = tc.beside
			require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: nsOf("a"), Verb: tc.verb}))
			require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

			h.start()

			assert.Equal(t, tc.want, h.reach("a", tc.want).Stage)
			assert.Len(t, h.core.restoredOnes(), tc.restored)
		})
	}
}

func TestRecovery_HowTheOwnRunEndedCannotBeReadYet_IsAskedAgain(
	t *testing.T,
) {
	h := newHarness(t)
	h.core.runtimes[nsOf("a")] = succeeded("a")
	h.core.readErr = assert.AnError
	h.core.listErr = apperrors.NewAffectedArrows(apperrors.ErrStateUnreadable, []domain.Namespace{nsOf("library")})
	require.NoError(t, h.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: nsOf("a"), Verb: downloadjob.VerbUpdate}))
	require.NoError(t, h.queue.Advance(t.Context(), "a", downloadjob.StageInstalling))

	h.start()
	assert.Equal(t, downloadjob.StageInstalling, h.stages()["a"])
	h.core.ownRowCanBeRead()
	h.endPauses()

	assert.Equal(t, downloadjob.StageDone, h.reach("a", downloadjob.StageDone).Stage)
	assert.Empty(t, h.core.restoredOnes())
}

func (h *harness) holdRead(
	number int64,
) *slowRead {
	held, reads := &slowRead{taken: make(chan struct{}), letOn: make(chan struct{})}, atomic.Int64{}
	h.core.onRead = func() {
		if reads.Add(1) == number {
			held.wait()
		}
	}
	return held
}

func TestGoOn_WhileTheRunnerStillWritesTheSameJob_ForgetsNothing(
	t *testing.T,
) {
	h := interruptedSwitch(t)
	h.runSince(succeeded("a"))
	h.core.readErr = assert.AnError
	triedAgain := h.holdRead(2)
	h.start()
	h.endPauses()
	<-triedAgain.taken

	h.runner.GoOn()
	h.enqueue("b", "c", "d")
	h.reach("d", downloadjob.StageQueued)
	h.core.heal()
	close(triedAgain.letOn)
	h.runner.Wake()

	h.reach("a", downloadjob.StageDone)
	assert.Equal(t, []string{"a"}, h.core.recorded)
}

func TestGoOn_ASwitchThatWaitedAndFailsAfterIt_WaitsNoMore(
	t *testing.T,
) {
	h := interruptedSwitch(t)
	h.runSince(succeeded("a"))
	require.NoError(t, h.queue.AwaitClosing(t.Context(), "a", nsOf("a")))
	waited := []domain.Namespace{}
	h.core.onRecord = func(job downloadjob.Job) error {
		waited = append(waited, job.WaitingFor)
		if job.WaitingFor == "" {
			return nil
		}
		return errors.Join(assert.AnError, h.queue.EndWait(context.Background(), job.ID))
	}

	h.start()
	h.runner.GoOn()
	h.endPauses()

	h.reach("a", downloadjob.StageDone)
	assert.Equal(t, []domain.Namespace{nsOf("a"), ""}, waited)
}
