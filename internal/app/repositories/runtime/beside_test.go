//go:build darwin || linux

package runtime_test

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/tests/liveness"
)

const reload = "reload"

func startWithMethod(
	t *testing.T,
	home string,
	method domainStep.StepList,
) (*programCore, domainRuntime.Execution) {
	t.Helper()
	core := startProgramCore(t, home, map[string]domainStep.StepList{
		domain.MethodExecute: runStep("exec sleep 300"),
		domain.MethodStop:    signalStep(domainStep.SignalKindKill),
		reload:               method,
	})
	return core, core.run(t)
}

func (c *programCore) besideRun(
	t *testing.T,
) domainRuntime.Execution {
	t.Helper()
	require.NoError(t, c.BeginExecution(context.Background(), testNs(), reload, nil))
	for rt := range c.recorded {
		if rt.Execution.Beside == nil || rt.Execution.Beside.PID == 0 {
			continue
		}
		run := *rt.Execution.Beside
		t.Cleanup(func() { _ = syscall.Kill(-run.PID, syscall.SIGKILL) })
		return run
	}
	return domainRuntime.Execution{}
}

func TestBeside_ItEnds_TheArrowRunsOn(
	t *testing.T,
) {
	core, run := startWithMethod(t, t.TempDir(), runStep("echo done"))

	require.NoError(t, core.BeginExecution(context.Background(), testNs(), reload, nil))
	ended := <-core.ended

	assert.Equal(t, domain.ArrowStateRunning, ended.State)
	assert.Equal(t, reload, ended.LastReturn.Method)
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, ended.LastReturn.Outcome)
	assert.Equal(t, domainRuntime.StepStatusCompleted, ended.LastReturn.Steps[0].Status)
	assert.Nil(t, ended.Execution.Beside)
	assert.Equal(t, run.PID, ended.Execution.PID)
	assert.True(t, liveness.IsAlive(t, run.PID))
}

func TestBeside_ASecondOne_IsRefused(
	t *testing.T,
) {
	core, _ := startWithMethod(t, t.TempDir(), runStep("exec sleep 300"))
	core.besideRun(t)

	assert.ErrorIs(t, core.BeginExecution(context.Background(), testNs(), reload, nil), apperrors.ErrStateViolation)
}

func TestBeside_AStop_EndsBoth(
	t *testing.T,
) {
	core, run := startWithMethod(t, t.TempDir(), runStep("exec sleep 300"))
	beside := core.besideRun(t)

	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	stopped := <-core.ended

	assert.Equal(t, domain.MethodStop, stopped.LastReturn.Method)
	assert.Equal(t, domain.ArrowStateReady, stopped.State)
	assert.False(t, liveness.IsAlive(t, run.PID))
	assert.False(t, liveness.IsAlive(t, beside.PID))
}

func TestBeside_TheArrowEnds_EndsItToo(
	t *testing.T,
) {
	core, run := startWithMethod(t, t.TempDir(), runStep("exec sleep 300"))
	beside := core.besideRun(t)

	require.NoError(t, syscall.Kill(-run.PID, syscall.SIGKILL))
	for ended := range core.ended {
		if ended.State == domain.ArrowStateReady {
			break
		}
	}

	assert.False(t, liveness.IsAlive(t, beside.PID))
}

func TestBeside_ItsSignal_ReachesTheArrowsProgram(
	t *testing.T,
) {
	home := t.TempDir()
	heard := filepath.Join(home, "heard")
	require.NoError(t, syscall.Mkfifo(heard, 0o600))
	core := startProgramCore(t, home, map[string]domainStep.StepList{
		domain.MethodExecute: runStep("trap 'echo asked > " + heard + "' INT; echo ready > " + heard + "; while :; do sleep 0.01; done"),
		reload:               signalStep(domainStep.SignalKindInterrupt),
	})
	run := core.run(t)
	_, err := os.ReadFile(heard)
	require.NoError(t, err)

	require.NoError(t, core.BeginExecution(context.Background(), testNs(), reload, nil))
	said, err := os.ReadFile(heard)
	require.NoError(t, err)
	ended := <-core.ended

	assert.Equal(t, "asked\n", string(said))
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, ended.LastReturn.Outcome)
	assert.Equal(t, domain.ArrowStateRunning, ended.State)
	assert.True(t, liveness.IsAlive(t, run.PID))
}

func TestBeside_CoreShutsDown_EndsItAndLeavesTheArrow(
	t *testing.T,
) {
	home := t.TempDir()
	core, run := startWithMethod(t, home, runStep("exec sleep 300"))
	beside := core.besideRun(t)

	require.NoError(t, core.Shutdown(context.Background()))

	assert.False(t, liveness.IsAlive(t, beside.PID))
	assert.True(t, liveness.IsAlive(t, run.PID))
	next := startProgramCore(t, home, nil)
	saved, err := next.GetRuntime(context.Background(), testNs())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateRunning, saved.State)
	assert.Nil(t, saved.Execution.Beside)
}

func TestBeside_CoreWasKilled_TheNextOneEndsItAndTakesTheArrowBack(
	t *testing.T,
) {
	ctx := context.Background()
	former, run := startWithMethod(t, t.TempDir(), runStep("exec sleep 300"))
	beside := former.besideRun(t)
	core, own := startWithMethod(t, t.TempDir(), runStep("exec sleep 300"))
	left := own
	left.ID, left.Beside = "killed", &beside
	core.save(t, domain.ArrowStateRunning, left)

	core.Start(ctx)

	assert.False(t, liveness.IsAlive(t, beside.PID))
	assert.True(t, liveness.IsAlive(t, run.PID))
	assert.True(t, liveness.IsAlive(t, own.PID))
	saved, err := core.GetRuntime(ctx, testNs())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateRunning, saved.State)
	assert.Nil(t, saved.Execution.Beside)
	assert.Equal(t, own.PID, saved.Execution.PID)

	again := core.besideRun(t)
	require.NoError(t, core.BeginStop(ctx, testNs()))
	for ended := range core.ended {
		if ended.LastReturn.Method == domain.MethodStop {
			break
		}
	}
	assert.False(t, liveness.IsAlive(t, again.PID), "a run beside an arrow that was taken back ends with it")
}

func TestListenEnded_ARunBesideTheArrowEndsFirst_HearsTheStop(
	t *testing.T,
) {
	ctx := context.Background()
	core, _ := startWithMethod(t, t.TempDir(), runStep("echo done"))
	heard, unsubscribe, err := core.ListenEnded(ctx, testNs())
	require.NoError(t, err)
	defer unsubscribe()
	require.NoError(t, core.BeginExecution(ctx, testNs(), reload, nil))
	require.Equal(t, reload, (<-core.ended).LastReturn.Method)

	require.NoError(t, core.BeginStop(ctx, testNs()))

	assert.Equal(t, domain.MethodStop, (<-heard).LastReturn.Method)
}

func TestBeside_ItsBegin_IsTold(
	t *testing.T,
) {
	core, _ := startWithMethod(t, t.TempDir(), runStep("echo done"))
	begun := make(chan domainRuntime.ArrowRuntime, 4)
	require.NoError(t, core.OnRuntimeBegun(func(_ context.Context, rt domainRuntime.ArrowRuntime) { begun <- rt }))

	require.NoError(t, core.BeginExecution(context.Background(), testNs(), reload, nil))
	<-core.ended

	told := <-begun
	require.NotNil(t, told.Execution.Beside)
	assert.Equal(t, reload, told.Execution.Beside.Method)
}
