package stopping

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

var recorded = domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 42, Birth: "1"}, Group: 42}}

func signalling(
	patience time.Duration,
	outcome domainRuntime.ExecutionOutcome,
) fakeRunner {
	return fakeRunner{run: func(
		ctx context.Context,
		target models.Target,
	) domainRuntime.ExecutionOutcome {
		_ = target.Signal(ctx, domainstep.SignalKindGraceful, patience)
		return outcome
	}}
}

func onlySteps(
	_ context.Context,
	_ models.Target,
) domainRuntime.ExecutionOutcome {
	return domainRuntime.ExecutionOutcomeSuccess
}

func requestOf(
	process domainRuntime.Process,
) models.RunRequest {
	return models.RunRequest{
		Process: process,
		Steps:   []domainstep.Step{domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, "", true)},
	}
}

func failuresOf(
	exec *models.ExecutionImpl,
) []models.Event {
	exec.Release()
	var failed []models.Event
	for ev := range exec.Events() {
		failed = append(failed, ev)
	}
	return failed
}

func TestStop_EndsOnlyOnceTheProgramIsGone(
	t *testing.T,
) {
	tests := map[string]struct {
		program *fakeProgram
		runner  fakeRunner
		waited  time.Duration
		outcome domainRuntime.ExecutionOutcome
	}{
		"it ends in the manifest's time": {
			program: &fakeProgram{isRunning: true, endsOn: domainstep.SignalKindGraceful},
			runner:  signalling(time.Second, domainRuntime.ExecutionOutcomeSuccess),
			waited:  time.Second,
			outcome: domainRuntime.ExecutionOutcomeSuccess,
		},
		"it goes on after the manifest's time": {
			program: &fakeProgram{isRunning: true, awaitErr: runtime.ErrStillRunning},
			runner:  signalling(time.Second, domainRuntime.ExecutionOutcomeSuccess),
			waited:  time.Second,
			outcome: domainRuntime.ExecutionOutcomeFailed,
		},
		"the manifest names no time": {
			program: &fakeProgram{isRunning: true, awaitErr: runtime.ErrStillRunning},
			runner:  signalling(0, domainRuntime.ExecutionOutcomeSuccess),
			waited:  models.SignalPatience,
			outcome: domainRuntime.ExecutionOutcomeFailed,
		},
		"the manifest signals nothing": {
			program: &fakeProgram{isRunning: true, awaitErr: runtime.ErrStillRunning},
			runner:  fakeRunner{run: onlySteps},
			waited:  models.SignalPatience,
			outcome: domainRuntime.ExecutionOutcomeFailed,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			exec := models.NewExecution(2)

			outcome := New(tc.runner.Run, &fakeRuntime{program: tc.program}).Stop(t.Context(), requestOf(recorded), nil, exec)

			assert.Equal(t, tc.outcome, outcome)
			assert.Equal(t, []time.Duration{tc.waited}, tc.program.patiences)
			assert.Equal(t, tc.program.Left(), exec.Left())
			failed := failuresOf(exec)
			require.Len(t, failed, map[domainRuntime.ExecutionOutcome]int{domainRuntime.ExecutionOutcomeFailed: 1}[outcome])
			assert.False(t, slices.ContainsFunc(failed, isOtherThanStillRunning))
		})
	}
}

func TestStop_NothingIsRunning_OnlyRunsItsSteps(
	t *testing.T,
) {
	given := models.Target(&target{})
	steps := fakeRunner{run: func(
		_ context.Context,
		target models.Target,
	) domainRuntime.ExecutionOutcome {
		given = target
		return domainRuntime.ExecutionOutcomeSuccess
	}}

	outcome := New(steps.Run, nil).Stop(t.Context(), requestOf(domainRuntime.Process{}), nil, models.NewExecution(2))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, outcome)
	assert.Nil(t, given)
}

func TestStop_TheRunStartsItsProgramOnlyNow_StopsThatOne(
	t *testing.T,
) {
	late := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 43, Birth: "2"}, Group: 43}}
	stopped := models.NewExecution(2)
	go func() {
		<-stopped.Halted()
		stopped.Emit(models.Event{Kind: models.EventKindPID, Process: late})
	}()
	programs := &fakeRuntime{program: &fakeProgram{isRunning: true, endsOn: domainstep.SignalKindGraceful}}

	outcome := New(signalling(0, domainRuntime.ExecutionOutcomeSuccess).Run, programs).
		Stop(t.Context(), requestOf(domainRuntime.Process{}), stopped, models.NewExecution(2))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, outcome)
	assert.Equal(t, late, programs.program.process)
	assert.Empty(t, programs.ended)
}

func TestStop_TheRunFollowsItsProgram_StopsItFromItsFirstOne(
	t *testing.T,
) {
	first := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 41, Birth: "1"}, Group: recorded.Group}}
	stopped := models.NewExecution(2)
	stopped.Emit(models.Event{Kind: models.EventKindPID, Process: first})
	stopped.Emit(models.Event{Kind: models.EventKindPID, Process: recorded})
	programs := &fakeRuntime{program: &fakeProgram{isRunning: true, endsOn: domainstep.SignalKindGraceful}}

	New(signalling(0, domainRuntime.ExecutionOutcomeSuccess).Run, programs).
		Stop(t.Context(), requestOf(recorded), stopped, models.NewExecution(2))

	assert.Equal(t, first, programs.program.process)
}

func runningIn(
	group int,
) *models.ExecutionImpl {
	exec := models.NewExecution(2)
	first := domainRuntime.ProcessID{PID: group, Birth: "2"}
	exec.Emit(models.Event{Kind: models.EventKindPID, Process: domainRuntime.Process{Family: domainRuntime.Family{ProcessID: first, Group: group}}})
	return exec
}

func isOtherThanStillRunning(
	ev models.Event,
) bool {
	return !errors.Is(ev.Err, runtime.ErrStillRunning)
}

func TestStop_CoreShutsDownMeanwhile(
	t *testing.T,
) {
	tests := map[string]struct {
		stopped *models.ExecutionImpl
		endErr  error
		ended   int
		isLeft  bool
	}{
		"the recorded program is taken up at the next start": {isLeft: true},
		"so is what its first one left":                      {stopped: runningIn(recorded.Group), isLeft: true},
		"one nobody recorded is ended for good":              {stopped: runningIn(43), ended: 1},
		"one that can't be ended is said":                    {stopped: runningIn(43), ended: 1, endErr: errors.New("refused"), isLeft: true},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			programs := &fakeRuntime{program: &fakeProgram{isRunning: true, awaitErr: context.Canceled}, endErr: tc.endErr}
			exec := models.NewExecution(2)

			outcome := New(signalling(0, domainRuntime.ExecutionOutcomeCancelled).Run, programs).
				Stop(ctx, requestOf(recorded), tc.stopped, exec)

			assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, outcome)
			assert.Len(t, programs.ended, tc.ended)
			assert.Equal(t, tc.isLeft, exec.Left() != nil)
			assert.Empty(t, failuresOf(exec))
		})
	}
}

func signalsAndSays(
	ctx context.Context,
	target models.Target,
) domainRuntime.ExecutionOutcome {
	if target.Signal(ctx, domainstep.SignalKindGraceful, 0) != nil {
		return domainRuntime.ExecutionOutcomeFailed
	}
	return domainRuntime.ExecutionOutcomeSuccess
}

func refusalsOf(
	exec *models.ExecutionImpl,
) int {
	return len(slices.DeleteFunc(failuresOf(exec), func(
		ev models.Event,
	) bool {
		return !errors.Is(ev.Err, ErrNotRecognised)
	}))
}

func TestStop_NobodyKnowsWhoseTheNumberIs_NeverSignalsAndSaysStoppedOnlyWhenItIsFree(
	t *testing.T,
) {
	unidentified := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 42}}}
	tests := map[string]struct {
		program *fakeProgram
		run     fakeRunner
		outcome domainRuntime.ExecutionOutcome
		left    *domainRuntime.Process
		failed  int
	}{
		"it is gone":              {&fakeProgram{}, fakeRunner{run: signalsAndSays}, domainRuntime.ExecutionOutcomeSuccess, nil, 0},
		"a step would signal it":  {&fakeProgram{isRunning: true}, fakeRunner{run: signalsAndSays}, domainRuntime.ExecutionOutcomeFailed, &unidentified, 0},
		"the steps didn't end it": {&fakeProgram{isRunning: true, awaitErr: runtime.ErrStillRunning}, fakeRunner{run: onlySteps}, domainRuntime.ExecutionOutcomeFailed, &unidentified, 1},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			exec := models.NewExecution(2)

			outcome := New(tc.run.Run, &fakeRuntime{program: tc.program}).Stop(t.Context(), requestOf(unidentified), nil, exec)

			assert.Equal(t, tc.outcome, outcome)
			assert.Equal(t, tc.left, exec.Left())
			assert.Empty(t, tc.program.signals)
			assert.Equal(t, tc.failed, refusalsOf(exec))
		})
	}
}

func TestStop_CoreEndsWhileNobodyKnowsWhoseItIs_KeepsTheOutcome(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	exec := models.NewExecution(2)
	program := &fakeProgram{isRunning: true, awaitErr: context.Canceled}
	unidentified := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 42}}}

	outcome := New(fakeRunner{run: onlySteps}.Run, &fakeRuntime{program: program}).Stop(ctx, requestOf(unidentified), nil, exec)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, outcome)
	assert.Equal(t, &unidentified, exec.Left())
	assert.Empty(t, failuresOf(exec))
}

func TestStop_TheNumberIsTakenByOneThatCannotBeRead_IsNotStopped(
	t *testing.T,
) {
	unidentified := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 42}}}
	exec := models.NewExecution(2)
	programs := &fakeRuntime{program: &fakeProgram{}, unread: os.ErrPermission}

	outcome := New(fakeRunner{run: onlySteps}.Run, programs).Stop(t.Context(), requestOf(unidentified), nil, exec)

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, outcome)
	assert.Equal(t, &unidentified, exec.Left())
	assert.Equal(t, 1, refusalsOf(exec))
}
