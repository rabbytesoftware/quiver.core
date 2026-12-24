//go:build darwin || linux

package process

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func TestUnixProcess_SetStatus_FinishedIsFinal(
	t *testing.T,
) {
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
	proc := startTestProcess(t, "echo hello")

	if proc.Status() != models.StatusRunning {
		t.Errorf("initial Status = %v, want %v", proc.Status(), models.StatusRunning)
	}

	proc.Wait(context.Background())

	if proc.Status() != models.StatusFinished {
		t.Errorf("final Status = %v, want %v", proc.Status(), models.StatusFinished)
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

func TestUnixProcess_StopWithTimeout_ContextCancelled(
	t *testing.T,
) {
	proc := startTestProcess(t, "sleep 10")
	defer proc.Kill(context.Background())
	unix, ok := proc.(*unixProcess)
	if !ok {
		t.Fatalf("process is %T, want *unixProcess", proc)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := unix.stopWithTimeout(ctx, 0, func() error { return nil }, models.StatusStopping)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("stopWithTimeout() with a cancelled context = %v, want context.Canceled", err)
	}
}

func TestStopWithTimeout_DeadlineExceeded(
	t *testing.T,
) {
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
		func() error { return nil },
		models.StatusStopping,
	)
	if err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Errorf("stopWithTimeout() = %v, want timeout error", err)
	}
}

func TestSignalPID_NonExistentPID(t *testing.T) {
	// PID 999999 almost certainly doesn't exist; expect ESRCH error.
	err := SignalPID(context.Background(), 999999, "graceful")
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

func TestUnixProcess_Kill_AlreadyFinished(
	t *testing.T,
) {
	proc := startTestProcess(t, "echo done")

	proc.Wait(context.Background())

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

	err := SignalPID(context.Background(), pid, "kill")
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

	err := SignalPID(context.Background(), pid, "graceful")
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

	err := SignalPID(context.Background(), pid, "interrupt")
	if err != nil {
		t.Errorf("SignalPID(interrupt) = %v, want nil", err)
	}
	proc.Wait(context.Background())
}

func TestSignalGroup_NonPositivePID(
	t *testing.T,
) {
	for _, pid := range []int{0, -1} {
		if err := signalGroup(pid, syscall.SIGTERM); err == nil {
			t.Errorf("signalGroup(%d) expected error, got nil", pid)
		}
	}
}

type group struct {
	proc    Process
	child   int
	printed *bufio.Reader
}

func startGroup(
	t *testing.T,
	ctx context.Context,
	command string,
) group {
	t.Helper()
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })

	config := models.NewConfig([]string{command})
	config.ShellWrap = true
	config.Output = writer
	proc, err := newProcess(ctx, config)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	t.Cleanup(func() { _ = syscall.Kill(-proc.PID(), syscall.SIGKILL) })

	printed := bufio.NewReader(reader)
	line, err := printed.ReadString('\n')
	require.NoError(t, err)
	child, err := strconv.Atoi(strings.TrimSpace(line))
	require.NoError(t, err)
	require.NotEqual(t, proc.PID(), child)
	return group{proc: proc, child: child, printed: printed}
}

func requireAllGone(
	t *testing.T,
	g group,
) {
	t.Helper()
	_, err := io.Copy(io.Discard, g.printed)
	require.NoError(t, err)
	<-g.proc.Done()
	assert.False(t, isAlive(g.proc.PID()))
}

func TestGroup_EveryWayToEndIt_ReachesTheChildToo(
	t *testing.T,
) {
	const waiting = "sleep 300 & echo $!; wait"
	testCases := []struct {
		name string
		end  func(
			context.CancelFunc,
			Process,
		) error
	}{
		{"kill", func(
			_ context.CancelFunc,
			proc Process,
		) error {
			return proc.Kill(context.Background())
		}},
		{"graceful signal", func(
			_ context.CancelFunc,
			proc Process,
		) error {
			return SignalPID(context.Background(), proc.PID(), domainstep.SignalKindGraceful)
		}},
		{"cancelled context", func(
			cancel context.CancelFunc,
			_ Process,
		) error {
			cancel()
			return nil
		}},
		{"end", func(
			_ context.CancelFunc,
			proc Process,
		) error {
			return End(context.Background(), proc.PID(), time.Minute, time.Tick(time.Millisecond))
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			g := startGroup(t, ctx, waiting)

			require.NoError(t, tc.end(cancel, g.proc))

			requireAllGone(t, g)
		})
	}
}

func TestEnd_LeaderIsGone_EndsWhatIsLeft(
	t *testing.T,
) {
	g := startGroup(t, t.Context(), "sleep 300 & echo $!")
	<-g.proc.Done()
	require.True(t, isAlive(g.child))

	require.NoError(t, End(t.Context(), g.proc.PID(), time.Minute, time.Tick(time.Millisecond)))

	requireAllGone(t, g)
}

func TestEnd_IgnoresTheRequest_IsKilledAfterThePatience(
	t *testing.T,
) {
	g := startGroup(t, t.Context(), "trap '' TERM; sleep 300 & echo $!; wait")

	require.NoError(t, End(t.Context(), g.proc.PID(), time.Millisecond, time.Tick(time.Millisecond)))

	requireAllGone(t, g)
}

func TestEnd_NothingThere_IsDone(
	t *testing.T,
) {
	proc := startTestProcess(t, "true")
	<-proc.Done()

	assert.NoError(t, End(t.Context(), proc.PID(), time.Minute, nil))
	assert.Error(t, End(t.Context(), 0, time.Minute, nil))
}

func TestSignal_ProcessThatLeadsNoGroup_ReachesOnlyThatProcess(
	t *testing.T,
) {
	g := startGroup(t, t.Context(), "exec 2>/dev/null; sleep 300 & echo $!; wait; echo parent lives")

	require.NoError(t, SignalPID(t.Context(), g.child, domainstep.SignalKindGraceful))

	line, err := g.printed.ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "parent lives\n", line)
}

func TestAskToEnd_SignalIsRefused_SaysSo(
	t *testing.T,
) {
	err := askToEnd(os.Getpid(), syscall.Signal(-1))

	assert.ErrorIs(t, err, syscall.EINVAL)
}
