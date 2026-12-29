//go:build darwin || linux

package runtime_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func sayPIDTo(
	t *testing.T,
	home string,
) (string, func() int) {
	t.Helper()
	begun := filepath.Join(home, "begun")
	require.NoError(t, syscall.Mkfifo(begun, 0o600))
	return "echo $$ > " + begun + "; ", func() int {
		t.Helper()
		said, err := os.ReadFile(begun)
		require.NoError(t, err)
		pid, err := strconv.Atoi(strings.TrimSpace(string(said)))
		require.NoError(t, err)
		t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
		return pid
	}
}

func isAlive(
	pid int,
) bool {
	status, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	said := strings.TrimSpace(string(status))
	return said != "" && !strings.HasPrefix(said, "Z")
}

func beginEarly(
	t *testing.T,
	core *programCore,
	readPID func() int,
) int {
	t.Helper()
	core.wizard.release = make(chan struct{})
	_, err := core.runtimes.Send(context.Background(), setRuntimeStateCmd{ns: testNs(), state: domain.ArrowStateReady})
	require.NoError(t, err)
	require.NoError(t, core.BeginExecution(context.Background(), testNs(), domain.MethodExecute, nil))
	return readPID()
}

func TestEarlyStop_ThePIDIsNotSavedYet_EndsTheProgram(
	t *testing.T,
) {
	home := t.TempDir()
	sayPID, readPID := sayPIDTo(t, home)
	core := startProgramCore(t, home, map[string]domainStep.StepList{
		domain.MethodExecute: runStep(sayPID + "exec sleep 300"),
		domain.MethodStop:    signalStep(domainStep.SignalKindKill),
	})
	pid := beginEarly(t, core, readPID)
	defer close(core.wizard.release)

	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	stopped := <-core.ended

	assert.Equal(t, domain.ArrowStateReady, stopped.State)
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, stopped.LastReturn.Outcome)
	assert.Equal(t, domainRuntime.StepStatusCompleted, stopped.LastReturn.Steps[0].Status)
	assert.False(t, isAlive(pid))
}

func TestEarlyStop_ItFails_TheArrowKeepsItsProgram(
	t *testing.T,
) {
	home := t.TempDir()
	sayPID, readPID := sayPIDTo(t, home)
	core := startProgramCore(t, home, map[string]domainStep.StepList{
		domain.MethodExecute: runStep("trap '' TERM; " + sayPID + "exec sleep 300"),
		domain.MethodStop:    {domainStep.NewSignalStep("stop", domainStep.SignalKindGraceful, "1ms", false)},
	})
	pid := beginEarly(t, core, readPID)
	defer close(core.wizard.release)

	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	failed := <-core.ended

	assert.Equal(t, domain.ArrowStateRunning, failed.State)
	require.NotNil(t, failed.Execution)
	assert.Equal(t, pid, failed.Execution.PID)
	assert.NotEmpty(t, failed.Execution.StartedAt)
}

func TestStop_OfARunWithMoreSteps_StartsNoFurtherOne(
	t *testing.T,
) {
	home := t.TempDir()
	next := filepath.Join(home, "next")
	core := startProgramCore(t, home, map[string]domainStep.StepList{
		domain.MethodExecute: {
			domainStep.NewRunStep("first", "exec sleep 300", false, "", false),
			domainStep.NewRunStep("next", "echo started > "+next, false, "", false),
		},
		domain.MethodStop: signalStep(domainStep.SignalKindKill),
	})
	core.run(t)

	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	stopped := <-core.ended
	<-core.wizard.run.Done()

	assert.Equal(t, domain.ArrowStateReady, stopped.State)
	assert.NoFileExists(t, next)
}
