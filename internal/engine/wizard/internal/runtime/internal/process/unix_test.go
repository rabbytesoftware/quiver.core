//go:build darwin || linux

package process

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func startTestProcess(
	t *testing.T,
	command string,
) Process {
	t.Helper()
	config := models.NewConfig([]string{command})
	config.ShellWrap = true
	config.OutputPath = newOutput(t)
	proc, err := newProcess(context.Background(), config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}
	return proc
}

func TestUnixProcess_Stop(t *testing.T) {
	proc := startTestProcess(t, "sleep 10")

	err := proc.Stop(context.Background())
	if err != nil {
		t.Errorf("Stop() error = %v", err)
	}
	if proc.Status() != models.StatusFinished {
		t.Errorf("Status = %v, want %v", proc.Status(), models.StatusFinished)
	}
}

func TestUnixProcess_Kill(t *testing.T) {
	proc := startTestProcess(t, "sleep 10")

	err := proc.Kill(context.Background())
	if err != nil {
		t.Errorf("Kill() error = %v", err)
	}
	if proc.Status() != models.StatusFinished {
		t.Errorf("Status = %v, want %v", proc.Status(), models.StatusFinished)
	}
}

func TestUnixProcess_Interrupt(t *testing.T) {
	proc := startTestProcess(t, "sleep 10")

	err := proc.Interrupt(context.Background())
	if err != nil {
		t.Errorf("Interrupt() error = %v", err)
	}
	if proc.Status() != models.StatusFinished {
		t.Errorf("Status = %v, want %v", proc.Status(), models.StatusFinished)
	}
}

// The exit watcher marks a process Finished as soon as it is gone. A stop that
// signalled it just before and marks it Stopping afterwards must not undo that:
// TestUnixProcess_Interrupt failed now and then with the process stuck "stopping".
func TestUnixProcess_SetStatus_FinishedIsFinal(t *testing.T) {
	proc := startTestProcess(t, "echo done")
	if err := proc.Wait(context.Background()); err != nil {
		t.Fatalf("Wait() error = %v", err)
	}
	unix, ok := proc.(*unixProcess)
	if !ok {
		t.Fatalf("process is %T, want *unixProcess", proc)
	}

	for _, late := range []models.Status{models.StatusStopping, models.StatusKilling, models.StatusRunning} {
		unix.setStatus(late)
		if got := proc.Status(); got != models.StatusFinished {
			t.Errorf("after setStatus(%v) Status = %v, want %v", late, got, models.StatusFinished)
		}
	}
}

func TestUnixProcess_Stop_InvalidState(t *testing.T) {
	proc := startTestProcess(t, "echo done")

	proc.Wait(context.Background())

	err := proc.Stop(context.Background())
	if !errors.Is(err, models.ErrInvalidState) {
		t.Errorf("Stop() on finished process = %v, want ErrInvalidState", err)
	}
}

func TestUnixProcess_StatusTransitions(t *testing.T) {
	word := newWordPipe(t)
	proc := startTestProcess(t, "read go < "+word.path)

	if proc.Status() != models.StatusRunning {
		t.Errorf("initial Status = %v, want %v", proc.Status(), models.StatusRunning)
	}

	word.say(t, "go\n")
	proc.Wait(context.Background())

	if proc.Status() != models.StatusFinished {
		t.Errorf("final Status = %v, want %v", proc.Status(), models.StatusFinished)
	}
}

func TestUnixProcess_OutputCapture(t *testing.T) {
	proc := startTestProcess(t, "echo hello")

	proc.Wait(context.Background())

	if got := printedBy(t, proc); got != "hello\n" {
		t.Errorf("printed %q, want %q", got, "hello\n")
	}
}

func TestUnixProcess_ExitCode(t *testing.T) {
	proc := startTestProcess(t, "exit 0")

	proc.Wait(context.Background())

	if code := proc.ExitCode(); code != 0 {
		t.Errorf("ExitCode() = %d, want 0", code)
	}
}

func TestUnixProcess_ExitCode_Nonzero(t *testing.T) {
	proc := startTestProcess(t, "exit 1")

	proc.Wait(context.Background())

	if code := proc.ExitCode(); code != 1 {
		t.Errorf("ExitCode() = %d, want 1", code)
	}
}

func TestUnixProcess_Done(t *testing.T) {
	proc := startTestProcess(t, "echo hello")

	proc.Wait(context.Background())

	select {
	case <-proc.Done():
	default:
		t.Error("Done() channel should be closed after process finishes")
	}
}

func TestUnixProcess_PID(t *testing.T) {
	proc := startTestProcess(t, "sleep 10")
	defer proc.Kill(context.Background())

	if proc.PID() <= 0 {
		t.Errorf("PID() = %d, want positive value", proc.PID())
	}
}

func TestEnvMapToSlice(t *testing.T) {
	env := map[string]string{"KEY": "value", "FOO": "bar"}
	result := envMapToSlice(env)

	if len(result) != 2 {
		t.Errorf("len = %d, want 2", len(result))
	}
	seen := make(map[string]bool)
	for _, kv := range result {
		seen[kv] = true
	}
	if !seen["KEY=value"] {
		t.Error("missing KEY=value")
	}
	if !seen["FOO=bar"] {
		t.Error("missing FOO=bar")
	}
}

func TestEnvMapToSlice_Nil(t *testing.T) {
	if result := envMapToSlice(nil); result != nil {
		t.Errorf("envMapToSlice(nil) = %v, want nil", result)
	}
}

func TestUnixProcess_Stop_ZeroTimeout(t *testing.T) {
	config := models.NewConfig([]string{"sleep", "10"})
	config.StopTimeout = 0

	proc, err := newProcess(context.Background(), config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}

	err = proc.Stop(context.Background())
	if err != nil {
		t.Errorf("Stop() with zero timeout = %v, want nil", err)
	}
}

func TestUnixProcess_Kill_ZeroTimeout(t *testing.T) {
	config := models.NewConfig([]string{"sleep", "10"})
	config.KillTimeout = 0

	proc, err := newProcess(context.Background(), config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}

	err = proc.Kill(context.Background())
	if err != nil {
		t.Errorf("Kill() with zero timeout = %v, want nil", err)
	}
}

func TestUnixProcess_StartCommon_InvalidBinary(t *testing.T) {
	config := models.NewConfig([]string{"/no/such/binary"})

	_, err := newProcess(context.Background(), config)
	if err == nil {
		t.Error("newProcess() with nonexistent binary expected error")
	}
}

func TestStartCommon_InvalidState(t *testing.T) {
	config := models.NewConfig([]string{"echo", "hello"})
	base, err := newBaseProcess(context.Background(), config)
	if err != nil {
		t.Fatalf("newBaseProcess() error = %v", err)
	}
	base.status = models.StatusRunning // simulate already-started

	err = base.startCommon()
	if !errors.Is(err, models.ErrInvalidState) {
		t.Errorf("startCommon() = %v, want ErrInvalidState", err)
	}
}

// The wait ends when the process exits or the context is done. Stop signals a
// `sleep` that exits at once, so with an already cancelled context both were
// ready and the select picked one at random: the test through Stop() failed now
// and then under load. Nothing is signalled here, so only the context can end it.
func TestUnixProcess_StopWithTimeout_ContextCancelled(t *testing.T) {
	proc := startTestProcess(t, "sleep 10")
	defer proc.Kill(context.Background())
	unix, ok := proc.(*unixProcess)
	if !ok {
		t.Fatalf("process is %T, want *unixProcess", proc)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already cancelled

	err := unix.stopWithTimeout(ctx, 0, func() error { return nil }, models.StatusStopping)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("stopWithTimeout() with a cancelled context = %v, want context.Canceled", err)
	}
}

func TestStopWithTimeout_DeadlineExceeded(t *testing.T) {
	config := models.NewConfig([]string{"sleep", "10"})
	proc, err := newProcess(context.Background(), config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}
	defer proc.Kill(context.Background())

	p := proc.(*unixProcess)
	err = p.stopWithTimeout(
		context.Background(),
		5*time.Millisecond,
		func() error { return nil }, // no signal — process stays alive
		models.StatusStopping,
	)
	if err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Errorf("stopWithTimeout() = %v, want timeout error", err)
	}
}

func TestSignalPID_NonExistentPID(t *testing.T) {
	// PID 999999 almost certainly doesn't exist; expect ESRCH error.
	err := signalPID(context.Background(), 999999, "graceful")
	if err == nil {
		t.Error("SignalPID(999999) expected error for nonexistent process, got nil")
	}
}

func TestStopWithTimeout_SendError(t *testing.T) {
	config := models.NewConfig([]string{"sleep", "10"})
	proc, err := newProcess(context.Background(), config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}
	defer proc.Kill(context.Background())

	p := proc.(*unixProcess)
	sendErr := errors.New("send failed")
	got := p.stopWithTimeout(
		context.Background(),
		5*time.Millisecond,
		func() error { return sendErr },
		models.StatusStopping,
	)
	if !errors.Is(got, sendErr) {
		t.Errorf("stopWithTimeout() = %v, want %v", got, sendErr)
	}
}

func TestStartCommon_ScannerContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	config := models.NewConfig([]string{"sh", "-c", "while true; do echo line; done"})
	proc, err := newProcess(ctx, config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}

	cancel()
	proc.Kill(context.Background())
	proc.Wait(context.Background())
}

func TestUnixProcess_ErrorCapture(t *testing.T) {
	proc := startTestProcess(t, "echo err >&2")

	proc.Wait(context.Background())

	if got := printedBy(t, proc); got != "err\n" {
		t.Errorf("printed %q, want %q", got, "err\n")
	}
}

func TestUnixProcess_Wait_CancelledContext(t *testing.T) {
	proc := startTestProcess(t, "sleep 10")
	defer proc.Kill(context.Background())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := proc.Wait(ctx)
	if err == nil {
		t.Error("Wait() with cancelled context should return error")
	}
}

func TestUnixProcess_Kill_AlreadyFinished(t *testing.T) {
	proc := startTestProcess(t, "echo done")

	proc.Wait(context.Background())

	// Kill on a finished process should not error (process gone is ok)
	err := proc.Kill(context.Background())
	if err != nil {
		t.Errorf("Kill() on finished process = %v, want nil", err)
	}
}

func TestSignalPID_Kill(t *testing.T) {
	proc := startTestProcess(t, "sleep 10")

	pid := proc.PID()
	if pid <= 0 {
		t.Fatalf("PID() = %d, want positive", pid)
	}

	err := signalPID(context.Background(), pid, "kill")
	if err != nil {
		t.Errorf("SignalPID(kill) = %v, want nil", err)
	}
	proc.Wait(context.Background())
}

func TestSignalPID_Graceful(t *testing.T) {
	proc := startTestProcess(t, "sleep 10")

	pid := proc.PID()
	if pid <= 0 {
		t.Fatalf("PID() = %d, want positive", pid)
	}

	err := signalPID(context.Background(), pid, "graceful")
	if err != nil {
		t.Errorf("SignalPID(graceful) = %v, want nil", err)
	}
	proc.Wait(context.Background())
}

func TestSignalPID_Interrupt(t *testing.T) {
	proc := startTestProcess(t, "sleep 10")

	pid := proc.PID()
	if pid <= 0 {
		t.Fatalf("PID() = %d, want positive", pid)
	}

	err := signalPID(context.Background(), pid, "interrupt")
	if err != nil {
		t.Errorf("SignalPID(interrupt) = %v, want nil", err)
	}
	proc.Wait(context.Background())
}

// startForkingShellProcess starts a shell-wrapped step whose /bin/sh is forced
// to fork a child and stay alive supervising it, and returns the process
// alongside the wrapper's PID and the forked child's PID.
//
// `sleep 300` on its own — the command the self-update fixture arrow runs — is
// the case CI actually hit, but whether a shell forks for it or exec-optimizes
// itself into it is shell- and version-dependent (dash on ubuntu-latest forks;
// the /bin/sh on a developer's macOS does not). Backgrounding plus `wait`
// forces the fork on every POSIX shell, so the bug reproduces here wherever
// this suite runs rather than only on the runner that happened to ship dash.
func startForkingShellProcess(
	t *testing.T,
	ctx context.Context,
	killTimeout time.Duration,
) (Process, int, int) {
	t.Helper()

	said := newWordPipe(t)
	config := models.NewConfig([]string{"sleep 300 & echo $! > " + said.path + "; wait"})
	config.ShellWrap = true
	config.OutputPath = newOutput(t)
	config.KillTimeout = killTimeout
	config.StopTimeout = killTimeout

	proc, err := newProcess(ctx, config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}

	pid := proc.PID()
	if pid <= 0 {
		t.Fatalf("PID() = %d, want positive", pid)
	}
	// Never leak a 300-second sleep past this test, whichever assertion fails.
	t.Cleanup(func() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	})

	line := said.next(t, proc)

	childPID, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("child PID %q: %v", line, err)
	}
	if childPID == pid {
		t.Fatalf("child PID %d equals wrapper PID %d: the shell did not fork", childPID, pid)
	}
	if !isAlive(childPID) {
		t.Fatalf("forked child %d is not alive: the premise of this test does not hold", childPID)
	}

	return proc, pid, childPID
}

// TestUnixProcess_Kill_ForkingShell_ReapsWrapperAndChild pins the CI failure
// this fix exists for. Killing only the wrapper's PID leaves the forked child
// running with the output it inherited still open, so the output is never
// released, cmd.Wait is never called, and the wrapper stays an unreaped zombie that isAlive — and therefore the wizard's
// ProcessAlive — reports as running forever.
//
// Both assertions below fail without the group-wide kill: Kill returns
// ErrKillTimeout because done never closes, and isAlive still answers true.
// Kill returning nil is itself the proof the child was reached: done closes
// only once every holder of the output is gone.
func TestUnixProcess_Kill_ForkingShell_ReapsWrapperAndChild(t *testing.T) {
	proc, pid, childPID := startForkingShellProcess(t, context.Background(), 5*time.Second)

	if err := proc.Kill(context.Background()); err != nil {
		t.Fatalf("Kill() error = %v, want nil (child %d kept the output open)", err, childPID)
	}
	if isAlive(pid) {
		t.Errorf("wrapper %d still reported alive after Kill: it was never reaped", pid)
	}
}

// TestSignalPID_ForkingShell_ReachesTheWholeGroup covers the same leak on the
// `signal` step path — the one a manifest's own `stop` lifecycle uses, and the
// path the self-update fixture arrow's stop step takes. A graceful signal that
// only reaches the wrapper shell leaves the step's real work running past what
// the user asked to stop.
func TestSignalPID_ForkingShell_ReachesTheWholeGroup(t *testing.T) {
	proc, pid, childPID := startForkingShellProcess(t, context.Background(), 5*time.Second)

	if err := signalPID(context.Background(), pid, "graceful"); err != nil {
		t.Fatalf("SignalPID(graceful) = %v, want nil", err)
	}

	select {
	case <-proc.Done():
	case <-time.After(5 * time.Second):
		t.Fatalf("process never settled: child %d outlived the signal to wrapper %d", childPID, pid)
	}
	if isAlive(pid) {
		t.Errorf("wrapper %d still reported alive after a graceful signal", pid)
	}
}

// TestUnixProcess_ContextCancel_ForkingShell_TakesTheGroup covers the last
// place a spawned process is killed by PID alone: exec.CommandContext's own
// cancellation, which is how wizard.Shutdown ends a one-shot lifecycle method.
// Cancelling has to reach whatever the step's shell forked, or the work
// outlives the daemon that asked for it.
func TestUnixProcess_ContextCancel_ForkingShell_TakesTheGroup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	proc, pid, childPID := startForkingShellProcess(t, ctx, 5*time.Second)

	cancel()

	select {
	case <-proc.Done():
	case <-time.After(5 * time.Second):
		t.Fatalf("process never settled after cancel: child %d outlived wrapper %d", childPID, pid)
	}
	if isAlive(pid) {
		t.Errorf("wrapper %d still reported alive after its context was cancelled", pid)
	}
}

// TestSignalGroup_NonPositivePID guards the one input that must never reach
// syscall.Kill: kill(0, sig) addresses the caller's own process group, which
// would take down the daemon itself.
func TestSignalGroup_NonPositivePID(t *testing.T) {
	for _, pid := range []int{0, -1} {
		if err := signalGroup(pid, syscall.SIGTERM); err == nil {
			t.Errorf("signalGroup(%d) expected error, got nil", pid)
		}
	}
}

func TestUnixProcess_WithEnv(t *testing.T) {
	config := models.NewConfig([]string{"sh", "-c", "echo $TEST_VAR"})
	config.Env["TEST_VAR"] = "hello_env"
	config.OutputPath = newOutput(t)

	proc, err := newProcess(context.Background(), config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}

	proc.Wait(context.Background())

	if got := printedBy(t, proc); got != "hello_env\n" {
		t.Errorf("printed %q, want %q", got, "hello_env\n")
	}
}

func TestSignalPID_AProgramThatIsGone_SaysSo(
	t *testing.T,
) {
	const pidOfNobody = 0x7FFFFFFC

	err := signalPID(context.Background(), pidOfNobody, domainstep.SignalKindKill)
	if !errors.Is(err, models.ErrProgramGone) {
		t.Errorf("signalPID() error = %v, want ErrProgramGone", err)
	}
}
