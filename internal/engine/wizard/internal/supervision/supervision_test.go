package supervision

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type fakeProgram struct {
	stopErr error
}

func (p *fakeProgram) HasEnded(
	_ context.Context,
) bool {
	return p.stopErr == nil
}

func (*fakeProgram) Signal(
	_ context.Context,
	_ domainstep.SignalKind,
) error {
	return nil
}

func (*fakeProgram) StopWithin(
	_ time.Duration,
) {
}

func (p *fakeProgram) AwaitStop(
	_ context.Context,
) error {
	return p.stopErr
}

func (*fakeProgram) AwaitEnd(
	_ context.Context,
) domainRuntime.ExecutionOutcome {
	return domainRuntime.ExecutionOutcomeUnknown
}

type fakeRuntime struct {
	wizrt.Runtime
	program *fakeProgram
	err     error
}

func (r fakeRuntime) Take(
	_ context.Context,
	_ int,
	_ string,
) (wizrt.Program, error) {
	return r.program, r.err
}

func hasSteps(
	steps []domainstep.Step,
) bool {
	return len(steps) > 0
}

func kindsOf(
	exec models.Execution,
) []models.EventKind {
	var kinds []models.EventKind
	for ev := range exec.Events() {
		kinds = append(kinds, ev.Kind)
	}
	return kinds
}

func TestRun_SettlesAStopByWhatBecameOfItsProgram(
	t *testing.T,
) {
	const succeeded, failed = domainRuntime.ExecutionOutcomeSuccess, domainRuntime.ExecutionOutcomeFailed
	living := &fakeProgram{stopErr: wizrt.ErrStillRunning}
	testCases := []struct {
		name      string
		pid       int
		runtime   fakeRuntime
		ofSteps   domainRuntime.ExecutionOutcome
		want      domainRuntime.ExecutionOutcome
		wantKinds []models.EventKind
	}{
		{name: "no program to stop", ofSteps: succeeded, want: succeeded},
		{name: "the program is already gone", pid: 42, runtime: fakeRuntime{err: wizrt.ErrProgramGone}, ofSteps: failed, want: failed},
		{name: "the program ends", pid: 42, runtime: fakeRuntime{program: &fakeProgram{}}, ofSteps: succeeded, want: succeeded},
		{name: "a step fails and the program has ended", pid: 42, runtime: fakeRuntime{program: &fakeProgram{}}, ofSteps: failed, want: failed},
		{
			name: "the program goes on", pid: 42, runtime: fakeRuntime{program: living},
			ofSteps: succeeded, want: domainRuntime.ExecutionOutcomeUnknown,
			wantKinds: []models.EventKind{models.EventKindStepFailed, models.EventKindStillRunning},
		},
		{
			name: "a step fails and the program goes on", pid: 42, runtime: fakeRuntime{program: living},
			ofSteps: failed, want: domainRuntime.ExecutionOutcomeUnknown,
			wantKinds: []models.EventKind{models.EventKindStillRunning},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			exec := models.NewExecution()
			req := models.RunRequest{PID: tc.pid, Steps: []domainstep.Step{domainstep.SignalStep{}}}

			got := New(tc.runtime, hasSteps).Run(context.Background(), req, exec, func(
				_ context.Context,
				_ models.RunRequest,
				_ wizrt.Program,
				_ *models.ExecutionImpl,
			) domainRuntime.ExecutionOutcome {
				return tc.ofSteps
			})
			exec.Finish(got)

			assert.Equal(t, tc.want, got)
			assert.Equal(t, append(tc.wantKinds, models.EventKindEnded), kindsOf(exec))
		})
	}
}

func TestResume_ReportsWhatBecameOfTheProgram(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		runtime   fakeRuntime
		steps     []domainstep.Step
		wantKinds []models.EventKind
	}{
		{name: "followed to its end", runtime: fakeRuntime{program: &fakeProgram{}}, wantKinds: []models.EventKind{models.EventKindEnded}},
		{name: "gone", runtime: fakeRuntime{err: wizrt.ErrProgramGone}, wantKinds: []models.EventKind{models.EventKindEnded}},
		{
			name: "no start time", runtime: fakeRuntime{err: wizrt.ErrStartUnknown},
			wantKinds: []models.EventKind{models.EventKindDetached, models.EventKindEnded},
		},
		{
			name: "with an interface", runtime: fakeRuntime{program: &fakeProgram{}}, steps: []domainstep.Step{domainstep.RunStep{}},
			wantKinds: []models.EventKind{models.EventKindDetached, models.EventKindEnded},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			exec := New(tc.runtime, hasSteps).Resume(context.Background(), models.RunRequest{Steps: tc.steps})

			assert.Equal(t, tc.wantKinds, kindsOf(exec))
			assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, exec.Outcome())
		})
	}
}
