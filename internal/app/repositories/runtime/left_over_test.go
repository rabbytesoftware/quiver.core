//go:build darwin || linux

package runtime_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/tests/liveness"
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
	assert.False(t, liveness.IsAlive(t, run.PID))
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
	assert.True(t, liveness.IsAlive(t, run.PID))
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

			assert.False(t, liveness.IsAlive(t, run.PID))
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

			assert.True(t, liveness.IsAlive(t, run.PID))
			state, err := core.GetState(context.Background(), testNs())
			require.NoError(t, err)
			assert.Equal(t, domain.ArrowStateAbsent, state)
		})
	}
}
