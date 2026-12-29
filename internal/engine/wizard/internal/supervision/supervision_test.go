package supervision

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type fakeProgram struct {
	stopErr   error
	signalErr error
	signals   []domainstep.SignalKind
}

func (p *fakeProgram) HasEnded(
	_ context.Context,
) bool {
	return p.stopErr == nil
}

func (p *fakeProgram) Signal(
	_ context.Context,
	kind domainstep.SignalKind,
) error {
	p.signals = append(p.signals, kind)
	return p.signalErr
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
	taken   *[]int
}

func (r fakeRuntime) Take(
	_ context.Context,
	pid int,
	_ string,
) (wizrt.Program, error) {
	if r.taken != nil {
		*r.taken = append(*r.taken, pid)
	}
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

			got := New(tc.runtime).Run(context.Background(), req, exec, func(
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
			exec := New(tc.runtime).Resume(context.Background(), models.RunRequest{Steps: tc.steps}, hasSteps)

			assert.Equal(t, tc.wantKinds, kindsOf(exec))
			assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, exec.Outcome())
		})
	}
}

func succeed(
	_ context.Context,
	_ models.RunRequest,
	_ wizrt.Program,
	_ *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	return domainRuntime.ExecutionOutcomeSuccess
}

func TestRun_AStopTakesTheProgramOfTheRunItStops(
	t *testing.T,
) {
	started := models.Event{Kind: models.EventKindPID, PID: 42, StartedAt: "1/1"}
	testCases := []struct {
		name      string
		stop      models.RunRequest
		become    func(run *models.ExecutionImpl)
		wantTaken []int
		wantKinds []models.EventKind
	}{
		{
			name: "it was not saved yet", stop: models.RunRequest{Stops: "run"},
			become:    func(run *models.ExecutionImpl) { run.Emit(started) },
			wantTaken: []int{42}, wantKinds: []models.EventKind{models.EventKindPID, models.EventKindEnded},
		},
		{
			name: "it was saved", stop: models.RunRequest{Stops: "run", PID: 42, StartedAt: "1/1"},
			become:    func(run *models.ExecutionImpl) { run.Emit(started) },
			wantTaken: []int{42}, wantKinds: []models.EventKind{models.EventKindEnded},
		},
		{
			name: "an earlier program of the run was saved", stop: models.RunRequest{Stops: "run", PID: 7, StartedAt: "1/0"},
			become:    func(run *models.ExecutionImpl) { run.Emit(started) },
			wantTaken: []int{42}, wantKinds: []models.EventKind{models.EventKindPID, models.EventKindEnded},
		},
		{
			name: "the run ends without another one", stop: models.RunRequest{Stops: "run", PID: 7, StartedAt: "1/0"},
			become:    func(run *models.ExecutionImpl) { run.Finish(domainRuntime.ExecutionOutcomeCancelled) },
			wantKinds: []models.EventKind{models.EventKindEnded},
		},
		{
			name: "the run is of an earlier Core", stop: models.RunRequest{Stops: "another", PID: 7, StartedAt: "1/0"},
			become:    func(*models.ExecutionImpl) {},
			wantTaken: []int{7}, wantKinds: []models.EventKind{models.EventKindEnded},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			var taken []int
			s := New(fakeRuntime{program: &fakeProgram{}, taken: &taken})
			run := s.Begin(models.RunRequest{ID: "run"})
			exec := s.Begin(tc.stop)
			ended := make(chan domainRuntime.ExecutionOutcome, 1)
			go func() { ended <- s.Run(context.Background(), tc.stop, exec, succeed) }()

			tc.become(run)

			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, <-ended)
			exec.Finish(domainRuntime.ExecutionOutcomeSuccess)
			assert.Equal(t, tc.wantTaken, taken)
			assert.Equal(t, tc.wantKinds, kindsOf(exec))
			assert.Equal(t, tc.stop.Stops == "run", run.IsHalted())
		})
	}
}

func TestRun_AStopCancelledWhileItWaits_SaysThatTheRunGoesOn(
	t *testing.T,
) {
	s := New(fakeRuntime{})
	s.Begin(models.RunRequest{ID: "run"})
	stop := models.RunRequest{Stops: "run"}
	exec := s.Begin(stop)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got := s.Run(ctx, stop, exec, succeed)
	exec.Finish(got)

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, got)
	assert.Equal(t, []models.EventKind{models.EventKindStillRunning, models.EventKindEnded}, kindsOf(exec))
}

func TestRun_ARunThatIsOver_IsNotWaitedFor(
	t *testing.T,
) {
	s := New(fakeRuntime{})
	req := models.RunRequest{ID: "run"}
	run := s.Begin(req)
	s.Run(context.Background(), req, run, succeed)
	stop := models.RunRequest{Stops: "run"}

	got := s.Run(context.Background(), stop, s.Begin(stop), succeed)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, got)
	assert.False(t, run.IsHalted())
}

func TestRun_AStopOfAProgramWithoutAStartTime_FailsAndLeavesItDetached(
	t *testing.T,
) {
	s := New(fakeRuntime{err: wizrt.ErrStartUnknown})
	stop := models.RunRequest{PID: 42, Steps: []domainstep.Step{domainstep.SignalStep{}}}
	exec := s.Begin(stop)

	exec.Finish(s.Run(context.Background(), stop, exec, func(
		context.Context,
		models.RunRequest,
		wizrt.Program,
		*models.ExecutionImpl,
	) domainRuntime.ExecutionOutcome {
		t.Error("a step of the stop ran")
		return domainRuntime.ExecutionOutcomeSuccess
	}))

	failed := <-exec.Events()
	assert.Equal(t, models.EventKindStepFailed, failed.Kind)
	assert.ErrorIs(t, failed.Err, wizrt.ErrStartUnknown)
	still := <-exec.Events()
	assert.Equal(t, models.EventKindStillRunning, still.Kind)
	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, still.Outcome)
	assert.Equal(t, []models.EventKind{models.EventKindDetached, models.EventKindEnded}, kindsOf(exec))
}

func TestRun_BesideARun(
	t *testing.T,
) {
	testCases := []struct {
		name        string
		arrow       string
		runtime     fakeRuntime
		want        domainRuntime.ExecutionOutcome
		wantProgram bool
	}{
		{name: "it gets the arrow's program", arrow: "arrow", runtime: fakeRuntime{program: &fakeProgram{}}, want: domainRuntime.ExecutionOutcomeSuccess, wantProgram: true},
		{name: "without its start time it gets none", arrow: "arrow", runtime: fakeRuntime{err: wizrt.ErrStartUnknown}, want: domainRuntime.ExecutionOutcomeSuccess},
		{name: "the arrow's run is over", arrow: "over", want: domainRuntime.ExecutionOutcomeCancelled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			s := New(tc.runtime)
			s.Begin(models.RunRequest{ID: "arrow"})
			req := models.RunRequest{ID: "beside", Beside: tc.arrow, PID: 42}
			hadProgram := false

			got := s.Run(context.Background(), req, s.Begin(req), func(
				_ context.Context,
				_ models.RunRequest,
				program wizrt.Program,
				_ *models.ExecutionImpl,
			) domainRuntime.ExecutionOutcome {
				hadProgram = program != nil
				return domainRuntime.ExecutionOutcomeSuccess
			})

			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantProgram, hadProgram)
		})
	}
}

func TestEndProgram(
	t *testing.T,
) {
	killed := []domainstep.SignalKind{domainstep.SignalKindKill}
	refused := errors.New("refused")
	testCases := []struct {
		name        string
		pid         int
		program     *fakeProgram
		takeErr     error
		want        error
		wantSignals []domainstep.SignalKind
	}{
		{name: "it is killed and waited for", pid: 42, program: &fakeProgram{}, wantSignals: killed},
		{name: "it goes on", pid: 42, program: &fakeProgram{stopErr: wizrt.ErrStillRunning}, want: wizrt.ErrStillRunning, wantSignals: killed},
		{name: "it ends before the signal", pid: 42, program: &fakeProgram{signalErr: wizrt.ErrProgramGone}, wantSignals: killed},
		{name: "it can't be signalled", pid: 42, program: &fakeProgram{signalErr: refused}, want: refused, wantSignals: killed},
		{name: "it is gone, or a stranger's", pid: 42, program: &fakeProgram{}, takeErr: wizrt.ErrProgramGone},
		{name: "it has no start time", pid: 42, program: &fakeProgram{}, takeErr: wizrt.ErrStartUnknown, want: wizrt.ErrStartUnknown},
		{name: "there is none", program: &fakeProgram{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			s := New(fakeRuntime{program: tc.program, err: tc.takeErr})

			err := s.EndProgram(context.Background(), models.RunRequest{ID: "killed", PID: tc.pid})

			assert.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.wantSignals, tc.program.signals)
		})
	}
}

func TestEndProgram_OfARunThatGoesOn_HaltsItAndTakesItsProgramOfTheMoment(
	t *testing.T,
) {
	var taken []int
	s := New(fakeRuntime{program: &fakeProgram{}, taken: &taken})
	run := s.Begin(models.RunRequest{ID: "install"})
	run.Emit(models.Event{Kind: models.EventKindPID, PID: 42})

	assert.NoError(t, s.EndProgram(context.Background(), models.RunRequest{ID: "install", PID: 7}))

	assert.True(t, run.IsHalted())
	assert.Equal(t, []int{42}, taken)
}

func TestEndProgram_DuringAStepWithoutAProgram_HaltsTheRunInAnyCase(
	t *testing.T,
) {
	s := New(fakeRuntime{})
	run := s.Begin(models.RunRequest{ID: "install"})
	over, cancel := context.WithCancel(context.Background())
	cancel()

	err := s.EndProgram(over, models.RunRequest{ID: "install"})

	assert.ErrorIs(t, err, context.Canceled)
	assert.True(t, run.IsHalted())
}
