//go:build darwin || linux

package runtime_test

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func startLeftOver(
	t *testing.T,
) (*programCore, domainRuntime.Execution) {
	t.Helper()
	core := startProgramCore(t, t.TempDir(), map[string]domainStep.StepList{
		domain.MethodExecute: runStep("exec sleep 300"),
		domain.MethodStop:    signalStep(domainStep.SignalKindKill),
	})
	return core, core.run(t)
}

func (c *programCore) save(
	t *testing.T,
	state domain.ArrowState,
	run domainRuntime.Execution,
) {
	t.Helper()
	_, err := c.runtimes.Send(context.Background(), setRuntimeStateCmd{ns: testNs(), state: state, exec: &run})
	require.NoError(t, err)
}

func TestLeftOver_StopOfADetachedArrow_EndsItsProgram(
	t *testing.T,
) {
	core, run := startLeftOver(t)
	_, err := core.runtimes.Send(context.Background(), commands.RecordDetached{Namespace: testNs()})
	require.NoError(t, err)

	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	stopped := <-core.ended

	assert.Equal(t, domain.ArrowStateReady, stopped.State)
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, stopped.LastReturn.Outcome)
	assert.False(t, isAlive(run.PID))
}

func TestLeftOver_StopWithoutAStartTime_FailsAndStaysDetached(
	t *testing.T,
) {
	core, run := startLeftOver(t)
	detached := make(chan domainRuntime.ArrowRuntime, 2)
	require.NoError(t, core.OnRuntimeDetached(func(_ context.Context, rt domainRuntime.ArrowRuntime) { detached <- rt }))
	unknown := run
	unknown.ID, unknown.StartedAt = "older", ""
	core.save(t, domain.ArrowStateRunning, unknown)
	_, err := core.runtimes.Send(context.Background(), commands.RecordDetached{Namespace: testNs()})
	require.NoError(t, err)
	<-detached

	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	failed := <-core.ended

	require.Equal(t, domainRuntime.ExecutionOutcomeFailed, failed.LastReturn.Outcome)
	require.NotNil(t, failed.LastReturn.Steps[0].Error)
	assert.Contains(t, *failed.LastReturn.Steps[0].Error, "start time was never recorded")
	left := <-detached
	assert.Equal(t, domain.ArrowStateDetached, left.State)
	assert.Equal(t, run.PID, left.Execution.PID)
	assert.True(t, isAlive(run.PID))
}

func TestLeftOver_CoreWasKilledDuringALifecycle_EndsTheProgramFirst(
	t *testing.T,
) {
	testCases := map[domain.ArrowState]string{
		domain.ArrowStateInstalling:   domain.MethodInstall,
		domain.ArrowStateUpdating:     domain.MethodUpdate,
		domain.ArrowStateUninstalling: domain.MethodUninstall,
	}
	for state, method := range testCases {
		t.Run(method, func(
			t *testing.T,
		) {
			core, run := startLeftOver(t)
			left := run
			left.ID, left.Method = "killed", method
			core.save(t, state, left)

			core.Start(context.Background())

			assert.False(t, isAlive(run.PID))
			recovered, err := core.GetRuntime(context.Background(), testNs())
			require.NoError(t, err)
			assert.Equal(t, domain.ArrowStateAbsent, recovered.State)
		})
	}
}

func TestLeftOver_ALifecycleWithAStrangersPID_SignalsNothing(
	t *testing.T,
) {
	for name, startedAt := range map[string]string{"another start": "1/1", "no start": ""} {
		t.Run(name, func(
			t *testing.T,
		) {
			core, run := startLeftOver(t)
			left := run
			left.ID, left.Method, left.StartedAt = "killed", domain.MethodInstall, startedAt
			core.save(t, domain.ArrowStateInstalling, left)

			core.Start(context.Background())

			assert.True(t, isAlive(run.PID))
			state, err := core.GetState(context.Background(), testNs())
			require.NoError(t, err)
			assert.Equal(t, domain.ArrowStateAbsent, state)
		})
	}
}

func TestEndProgram_OfALifecycleThatRuns_StartsNoFurtherStep(
	t *testing.T,
) {
	home := t.TempDir()
	next := filepath.Join(home, "next")
	core := startProgramCore(t, home, map[string]domainStep.StepList{
		domain.MethodInstall: {
			domainStep.NewRunStep("first", "exec sleep 300", false, "", false),
			domainStep.NewRunStep("next", "echo started > "+next, false, "", false),
		},
	})
	require.NoError(t, core.BeginInstall(context.Background(), testNs(), nil))
	run := *(<-core.recorded).Execution
	t.Cleanup(func() { _ = syscall.Kill(-run.PID, syscall.SIGKILL) })

	require.NoError(t, core.EndProgram(context.Background(), testNs()))
	<-core.ended

	assert.False(t, isAlive(run.PID))
	assert.NoFileExists(t, next)
}

func TestEndProgram_WithoutAStartTime_FailsAndSaysWhy(
	t *testing.T,
) {
	core, run := startLeftOver(t)
	left := run
	left.ID, left.StartedAt = "older", ""
	stop := domainRuntime.Execution{ID: "stop", Method: domain.MethodStop, Stopping: &left}
	core.save(t, domain.ArrowStateStopping, stop)

	err := core.EndProgram(context.Background(), testNs())

	assert.ErrorContains(t, err, "start time was never recorded")
	assert.True(t, isAlive(run.PID))
}

func TestEndProgram_NothingRuns_DoesNothing(
	t *testing.T,
) {
	core := startProgramCore(t, t.TempDir(), nil)
	require.NoError(t, core.EndProgram(context.Background(), testNs()))

	core.save(t, domain.ArrowStateInstalling, domainRuntime.Execution{ID: "download", Method: domain.MethodInstall})
	assert.NoError(t, core.EndProgram(context.Background(), testNs()))
}
