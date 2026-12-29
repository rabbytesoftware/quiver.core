package models

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestExecution_EmitAndDrain(
	t *testing.T,
) {
	exec := NewExecution(2)

	exec.Emit(Event{Kind: EventKindStepStarted, StepIndex: 0})
	exec.Finish(domainRuntime.ExecutionOutcomeSuccess)

	var events []Event
	for e := range exec.Events() {
		events = append(events, e)
	}

	if len(events) != 2 {
		t.Fatalf("got %d events, want 2", len(events))
	}
	if events[0].Kind != EventKindStepStarted {
		t.Errorf("events[0].Kind = %v, want %v", events[0].Kind, EventKindStepStarted)
	}
	if events[1].Kind != EventKindEnded {
		t.Errorf("events[1].Kind = %v, want %v", events[1].Kind, EventKindEnded)
	}
	if events[1].Outcome != domainRuntime.ExecutionOutcomeSuccess {
		t.Errorf("events[1].Outcome = %v, want %v", events[1].Outcome, domainRuntime.ExecutionOutcomeSuccess)
	}

	select {
	case <-exec.Done():
	default:
		t.Error("Done() should be closed after Finish()")
	}

	if exec.Outcome() != domainRuntime.ExecutionOutcomeSuccess {
		t.Errorf("Outcome() = %v, want %v", exec.Outcome(), domainRuntime.ExecutionOutcomeSuccess)
	}
}

func TestExecution_NobodyListensYet_KeepsEveryEventOfItsSteps(
	t *testing.T,
) {
	const steps = 20
	exec := NewExecution(steps)
	perStep := []EventKind{EventKindStepStarted, EventKindSurface, EventKindPID, EventKindPID, EventKindSurfaceClosed, EventKindStepFailed}
	for i := range steps * len(perStep) {
		exec.Emit(Event{Kind: perStep[i%len(perStep)], StepIndex: i / len(perStep)})
	}
	exec.Emit(Event{Kind: EventKindStepFailed, StepIndex: steps - 1})
	exec.Finish(domainRuntime.ExecutionOutcomeFailed)

	var last Event
	count := 0
	for ev := range exec.Events() {
		last = ev
		count++
	}

	assert.Equal(t, steps*len(perStep)+2, count)
	last.Saved = nil
	assert.Equal(t, Event{Kind: EventKindEnded, Outcome: domainRuntime.ExecutionOutcomeFailed}, last)
}

func TestExecution_OutcomeBeforeFinish(
	t *testing.T,
) {
	exec := NewExecution(2)

	if exec.Outcome() != "" {
		t.Errorf("Outcome() before Finish = %q, want empty", exec.Outcome())
	}
}

func halting(
	exec *ExecutionImpl,
) <-chan domainRuntime.Process {
	found := make(chan domainRuntime.Process, 1)
	go func() { found <- exec.Halt() }()
	return found
}

func TestHalt_WaitsUntilTheRunKnowsItsProgramOrIsOver(
	t *testing.T,
) {
	started := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 42, Birth: "1"}, Group: 42}}
	left := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 43, Birth: "2"}, Group: 42}}
	tests := map[string]struct {
		before func(*ExecutionImpl)
		during func(*ExecutionImpl)
		want   domainRuntime.Process
	}{
		"a program is running": {
			before: func(e *ExecutionImpl) { e.Emit(Event{Kind: EventKindPID, Process: started}) },
			during: func(*ExecutionImpl) {},
			want:   started,
		},
		"its first one left another": {
			before: func(e *ExecutionImpl) {
				e.Emit(Event{Kind: EventKindPID, Process: started})
				e.Emit(Event{Kind: EventKindPID, Process: left})
			},
			during: func(*ExecutionImpl) {},
			want:   started,
		},
		"a program is starting": {
			before: func(*ExecutionImpl) {},
			during: func(e *ExecutionImpl) { e.Emit(Event{Kind: EventKindPID, Process: started}) },
			want:   started,
		},
		"its last program has ended": {
			before: func(e *ExecutionImpl) {
				e.Emit(Event{Kind: EventKindPID, Process: started})
				e.Emit(Event{Kind: EventKindStepCompleted})
			},
			during: func(e *ExecutionImpl) { e.Finish(domainRuntime.ExecutionOutcomeCancelled) },
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			exec := NewExecution(2)
			tc.before(exec)
			found := halting(exec)
			<-exec.Halted()

			tc.during(exec)

			assert.Equal(t, tc.want, <-found)
		})
	}
}

func withAProgram() *ExecutionImpl {
	exec := NewExecution(2)
	exec.Emit(Event{Kind: EventKindPID, Process: domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 42, Birth: "1"}}}})
	return exec
}

func TestLift_AnotherHaltIsHeardAnew(
	t *testing.T,
) {
	exec := withAProgram()
	exec.Halt()
	first := exec.Halted()
	<-first

	exec.Lift()
	second := exec.Halted()
	assert.NotEqual(t, first, second)
	assert.True(t, exec.AwaitVerdict(t.Context()))

	exec.Halt()
	<-second
}

func TestAwaitVerdict_WaitsForTheStopThatHaltedIt(
	t *testing.T,
) {
	tests := map[string]struct {
		say  func(*ExecutionImpl)
		want bool
	}{
		"lifted":                       {(*ExecutionImpl).Lift, true},
		"upheld":                       {(*ExecutionImpl).Uphold, false},
		"upheld, whatever comes after": {func(e *ExecutionImpl) { e.Uphold(); e.Uphold(); e.Lift() }, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			exec := NewExecution(2)
			halted := halting(exec)
			<-exec.Halted()
			goesOn := make(chan bool, 1)
			go func() { goesOn <- exec.AwaitVerdict(t.Context()) }()
			assert.Empty(t, <-halted, "a run that waits has no program")

			tc.say(exec)

			assert.Equal(t, tc.want, <-goesOn)
		})
	}
}

func TestLift_OneOfTwoStops_TheOtherStillHolds(
	t *testing.T,
) {
	exec := withAProgram()
	exec.Halt()
	exec.Halt()

	exec.Lift()

	<-exec.Halted()
	exec.Uphold()
	assert.False(t, exec.AwaitVerdict(t.Context()))
}

func TestAwaitVerdict_TheContextEnds_DoesNotGoOn(
	t *testing.T,
) {
	exec := withAProgram()
	exec.Halt()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.False(t, exec.AwaitVerdict(ctx))
}

func TestAwaitSaved_AnswersWhatTheReaderOfTheEndSays(
	t *testing.T,
) {
	exec := NewExecution(2)
	exec.Finish(domainRuntime.ExecutionOutcomeFailed)
	(<-exec.Events()).Answer(assert.AnError)
	require.ErrorIs(t, exec.AwaitSaved(t.Context()), assert.AnError)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.ErrorIs(t, exec.AwaitSaved(ctx), context.Canceled)
}

func TestLeave_SaysWhatIsStillRunning(
	t *testing.T,
) {
	exec := NewExecution(2)
	assert.Nil(t, exec.Left())

	left := &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 42, Birth: "1"}}}
	exec.Leave(left)

	assert.Equal(t, left, exec.Left())
}

func answering(
	err error,
) func(
	ev Event,
) {
	return func(
		ev Event,
	) {
		ev.Answer(err)
	}
}

func answerNext(
	e *ExecutionImpl,
	answer func(
		ev Event,
	),
) {
	answer(<-e.Events())
}

func silent(
	Event,
) {
}

func TestRecord_WaitsForTheAnswerOrTheEnd(
	t *testing.T,
) {
	over, cancel := context.WithCancel(t.Context())
	cancel()
	tests := map[string]struct {
		ctx    context.Context
		answer func(
			ev Event,
		)
		want error
	}{
		"it is saved":        {t.Context(), answering(nil), nil},
		"it can't be saved":  {t.Context(), answering(assert.AnError), assert.AnError},
		"nobody answers any": {over, silent, context.Canceled},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			e := NewExecution(1)
			go answerNext(e, tc.answer)

			assert.Equal(t, tc.want, e.Record(tc.ctx, domainRuntime.Process{}))
		})
	}
}

func TestAnswer_NobodyAsked_IsNothing(
	t *testing.T,
) {
	assert.NotPanics(t, func() { Event{}.Answer(nil) })
}
