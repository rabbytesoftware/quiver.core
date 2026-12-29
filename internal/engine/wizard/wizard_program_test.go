//go:build darwin || linux

package wizard

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func newWizard(
	t *testing.T,
) Wizard {
	t.Helper()
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)
	return w
}

func startProgram(
	t *testing.T,
	w Wizard,
	command string,
) (Execution, Event) {
	t.Helper()
	run := w.Start(context.Background(), RunRequest{
		Method:  domain.MethodExecute,
		Steps:   []domainstep.Step{domainstep.NewRunStep("run", command, false, "", true)},
		WorkDir: os.TempDir(),
	})
	for ev := range run.Events() {
		if ev.Kind != EventKindPID {
			continue
		}
		t.Cleanup(func() { _ = syscall.Kill(-ev.PID, syscall.SIGKILL) })
		return run, ev
	}
	require.FailNow(t, "the program was never reported")
	return nil, Event{}
}

func startProgramWithChild(
	t *testing.T,
	w Wizard,
	childFirst string,
) (Execution, Event) {
	t.Helper()
	begun := filepath.Join(t.TempDir(), "begun")
	require.NoError(t, syscall.Mkfifo(begun, 0o600))
	run, program := startProgram(t, w, "("+childFirst+"echo ready > "+begun+"; exec sleep 300) & wait")
	_, err := os.ReadFile(begun)
	require.NoError(t, err)
	return run, program
}

func stopRequest(
	program Event,
	kind domainstep.SignalKind,
	timeout string,
) RunRequest {
	return RunRequest{
		Method:    domain.MethodStop,
		Steps:     []domainstep.Step{domainstep.NewSignalStep("stop", kind, timeout, true)},
		PID:       program.PID,
		StartedAt: program.StartedAt,
	}
}

func TestWizard_Stop_OfAStrangerWithThePID_SignalsNothing(
	t *testing.T,
) {
	w := newWizard(t)
	_, stranger := startProgram(t, w, "sleep 300")
	ours := stranger
	ours.StartedAt = "1/1"

	rec := collectEvents(w.Start(context.Background(), stopRequest(ours, domainstep.SignalKindKill, "")))

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rec.Outcome)
	assert.NoError(t, syscall.Kill(-stranger.PID, 0))
}

func TestWizard_Stop_WhenTheProgramEnds_Succeeds(
	t *testing.T,
) {
	w := newWizard(t)
	run, program := startProgramWithChild(t, w, "")

	rec := collectEvents(w.Start(context.Background(), stopRequest(program, domainstep.SignalKindGraceful, "")))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	<-run.Done()
}

func TestWizard_Stop_AMemberOfTheGroupGoesOn_FailsAndCanBeRepeated(
	t *testing.T,
) {
	w := newWizard(t)
	run, program := startProgramWithChild(t, w, "trap '' TERM; ")

	stop := w.Start(context.Background(), stopRequest(program, domainstep.SignalKindGraceful, "1ms"))
	still, reason := failedStop(t, stop)
	assert.Contains(t, reason.Error(), strconv.Itoa(program.PID))
	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, still.Outcome)

	again := collectEvents(w.Start(context.Background(), stopRequest(program, domainstep.SignalKindKill, "")))
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, again.Outcome)
	<-run.Done()
	<-stop.Done()
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, stop.Outcome())
}

func failedStop(
	t *testing.T,
	stop Execution,
) (still Event, reason error) {
	t.Helper()
	for ev := range stop.Events() {
		if ev.Kind == EventKindStepFailed {
			reason = ev.Err
		}
		if ev.Kind == EventKindStillRunning {
			return ev, reason
		}
	}
	require.FailNow(t, "the stop never said that the program is still running")
	return Event{}, nil
}

func TestWizard_Shutdown_DuringAStop_LeavesTheProgramRunning(
	t *testing.T,
) {
	w := newWizard(t)
	_, program := startProgram(t, w, "sleep 300")
	req := stopRequest(program, domainstep.SignalKindGraceful, "")
	req.Steps = []domainstep.Step{domainstep.NewRunStep("wait", "sleep 300", false, "", true)}
	req.WorkDir = os.TempDir()
	stop := w.Start(context.Background(), req)
	for ev := range stop.Events() {
		if ev.Kind == EventKindPID {
			break
		}
	}

	require.NoError(t, w.Shutdown(context.Background()))

	still, _ := failedStop(t, stop)
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, still.Outcome)
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, stop.Outcome())
	assert.NoError(t, syscall.Kill(-program.PID, 0))
}

func resumeRequest(
	program Event,
	step domainstep.RunStep,
) RunRequest {
	return RunRequest{
		Method:    domain.MethodExecute,
		Steps:     []domainstep.Step{step},
		PID:       program.PID,
		StartedAt: program.StartedAt,
	}
}

func TestWizard_Resume_ALivingProgram_ReportsItsEnd(
	t *testing.T,
) {
	_, program := startProgram(t, newWizard(t), "sleep 300")
	next := newWizard(t)
	resumed := next.Resume(context.Background(), resumeRequest(program, domainstep.RunStep{}))
	require.Empty(t, resumed.Events())

	stopped := collectEvents(next.Start(context.Background(), stopRequest(program, domainstep.SignalKindKill, "")))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, stopped.Outcome)
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, collectEvents(resumed).Outcome)
}

func TestWizard_Resume_EndsAtOnceUnlessTheProgramCanBeFollowed(
	t *testing.T,
) {
	w := newWizard(t)
	_, living := startProgram(t, w, "sleep 300")
	stranger, fromOlderCore := living, living
	stranger.StartedAt = "1/1"
	fromOlderCore.StartedAt = ""
	plain := domainstep.RunStep{}
	testCases := []struct {
		name string
		req  RunRequest
		want []EventKind
	}{
		{name: "nothing was saved", req: resumeRequest(Event{}, plain), want: []EventKind{EventKindEnded}},
		{name: "the pid is a stranger's", req: resumeRequest(stranger, plain), want: []EventKind{EventKindEnded}},
		{
			name: "it has no start time",
			req:  resumeRequest(fromOlderCore, plain),
			want: []EventKind{EventKindDetached, EventKindEnded},
		},
		{
			name: "it has an interface",
			req:  resumeRequest(living, plain.WithUI(domainstep.UIOptions{Static: "."})),
			want: []EventKind{EventKindDetached, EventKindEnded},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			exec := w.Resume(context.Background(), tc.req)
			<-exec.Done()
			var got []EventKind
			for ev := range exec.Events() {
				got = append(got, ev.Kind)
			}
			assert.Equal(t, tc.want, got)
			assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, exec.Outcome())
		})
	}
}

func TestWizard_Resume_Cancelled_LeavesTheProgramAlone(
	t *testing.T,
) {
	w := newWizard(t)
	_, program := startProgram(t, w, "sleep 300")
	ctx, cancel := context.WithCancel(context.Background())
	resumed := w.Resume(ctx, resumeRequest(program, domainstep.RunStep{}))

	cancel()

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, collectEvents(resumed).Outcome)
	assert.NoError(t, syscall.Kill(-program.PID, 0))
}
