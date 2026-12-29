//go:build darwin || linux

package runtime_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	runtimeMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type programCore struct {
	runtime.Runtime
	runtimes asynx.Asynx[domainRuntime.ArrowRuntime]
	wizard   *heldWizard
	recorded chan domainRuntime.ArrowRuntime
	ended    chan domainRuntime.ArrowRuntime
}

func startProgramCore(
	t *testing.T,
	home string,
	steps map[string]domainStep.StepList,
) *programCore {
	t.Helper()
	events, err := sqlite.NewEventStore(filepath.Join(home, "events.db"))
	require.NoError(t, err)
	snapshots, err := sqlite.NewSnapshotStore(filepath.Join(home, "snapshots.db"))
	require.NoError(t, err)
	runtimes, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(events).
		WithSnapshotStore(snapshots).
		Build()
	require.NoError(t, err)
	engine, err := wizardPkg.New(nil, 0, wizardPkg.WithSandboxHome(home))
	require.NoError(t, err)
	wizard := &heldWizard{Wizard: engine}

	assembler := &runtimeMocks.MockAssembler{AssembleFn: func(
		_ context.Context,
		_ domain.Namespace,
		method string,
		_ map[string]string,
	) (runtime.ResolvedExecution, error) {
		resolved := runtime.ResolvedExecution{WorkDir: home, Steps: steps[method]}
		if method == reload {
			resolved.AvailableIn = []domain.ArrowState{domain.ArrowStateRunning}
		}
		return resolved, nil
	}}
	f := catToFuncs(&runtimeMocks.MockArrow{})
	repository, err := runtime.NewTestable(
		runtimes, wizard, assembler,
		f.markInstalled, f.markUninstalled, f.markLastUsed, f.hasDependents, f.listArrows,
		func(context.Context) ([]domain.Namespace, error) { return []domain.Namespace{testNs()}, nil },
	)
	require.NoError(t, err)

	core := &programCore{
		Runtime:  repository,
		runtimes: runtimes,
		wizard:   wizard,
		recorded: make(chan domainRuntime.ArrowRuntime, 16),
		ended:    make(chan domainRuntime.ArrowRuntime, 16),
	}
	require.NoError(t, core.OnRuntimePIDRecorded(func(_ context.Context, rt domainRuntime.ArrowRuntime) { core.recorded <- rt }))
	require.NoError(t, core.OnRuntimeEnded(func(_ context.Context, rt domainRuntime.ArrowRuntime) { core.ended <- rt }))
	t.Cleanup(func() { _ = core.Shutdown(context.Background()) })
	return core
}

func (c *programCore) run(
	t *testing.T,
) domainRuntime.Execution {
	t.Helper()
	_, err := c.runtimes.Send(context.Background(), setRuntimeStateCmd{ns: testNs(), state: domain.ArrowStateReady})
	require.NoError(t, err)
	require.NoError(t, c.BeginExecution(context.Background(), testNs(), domain.MethodExecute, nil))

	run := *(<-c.recorded).Execution
	t.Cleanup(func() { _ = syscall.Kill(-run.PID, syscall.SIGKILL) })
	return run
}

func runStep(
	command string,
) domainStep.StepList {
	return domainStep.StepList{domainStep.NewRunStep("run", command, false, "", true)}
}

func signalStep(
	kind domainStep.SignalKind,
) domainStep.StepList {
	return domainStep.StepList{domainStep.NewSignalStep("stop", kind, "", false)}
}

func TestProgram_ItsStartIsSavedBesideThePID(
	t *testing.T,
) {
	home := t.TempDir()
	core := startProgramCore(t, home, map[string]domainStep.StepList{
		domain.MethodExecute: runStep("sleep 300"),
		domain.MethodStop:    signalStep(domainStep.SignalKindKill),
	})

	run := core.run(t)
	require.NotEmpty(t, run.StartedAt)

	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	stopped := <-core.ended
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, stopped.LastReturn.Outcome)
	assert.Equal(t, domainRuntime.StepStatusCompleted, stopped.LastReturn.Steps[0].Status)
}

func runIgnoringTERM(
	t *testing.T,
	home string,
) (*programCore, map[string]domainStep.StepList, domainRuntime.Execution) {
	t.Helper()
	begun := filepath.Join(home, "begun")
	require.NoError(t, syscall.Mkfifo(begun, 0o600))
	steps := map[string]domainStep.StepList{
		domain.MethodExecute: runStep("trap '' TERM; echo ready > " + begun + "; exec sleep 300"),
		domain.MethodStop:    {domainStep.NewSignalStep("stop", domainStep.SignalKindGraceful, "1ms", false)},
	}
	core := startProgramCore(t, home, steps)
	run := core.run(t)
	_, err := os.ReadFile(begun)
	require.NoError(t, err)
	return core, steps, run
}

func TestProgram_AFailedStop_LeavesItRunningAndStoppable(
	t *testing.T,
) {
	core, steps, run := runIgnoringTERM(t, t.TempDir())

	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	failed := <-core.ended
	assert.Equal(t, domain.ArrowStateRunning, failed.State)
	assert.Equal(t, domain.MethodStop, failed.LastReturn.Method)
	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, failed.LastReturn.Outcome)
	assert.Contains(t, *failed.LastReturn.Steps[0].Error, strconv.Itoa(run.PID))
	assert.Equal(t, domain.MethodExecute, failed.Execution.Method)
	assert.Equal(t, run.PID, failed.Execution.PID)
	assert.Equal(t, run.StartedAt, failed.Execution.StartedAt)

	steps[domain.MethodStop] = signalStep(domainStep.SignalKindKill)
	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	stopped := <-core.ended
	assert.Equal(t, domain.ArrowStateReady, stopped.State)
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, stopped.LastReturn.Outcome)
}

func TestProgram_AfterAFailedStop_ItsEndIsStillReported(
	t *testing.T,
) {
	core, _, run := runIgnoringTERM(t, t.TempDir())
	require.NoError(t, core.BeginStop(context.Background(), testNs()))
	require.Equal(t, domain.ArrowStateRunning, (<-core.ended).State)

	require.NoError(t, syscall.Kill(-run.PID, syscall.SIGKILL))

	ended := <-core.ended
	assert.Equal(t, domain.ArrowStateReady, ended.State)
	assert.Equal(t, domain.MethodExecute, ended.LastReturn.Method)
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, ended.LastReturn.Outcome)
}

func TestProgram_ItsCoreWasStartedAgain_IsRunningAndStoppable(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		savedAsOf func(run domainRuntime.Execution) setRuntimeStateCmd
	}{
		{
			name: "while it ran",
			savedAsOf: func(run domainRuntime.Execution) setRuntimeStateCmd {
				return setRuntimeStateCmd{ns: testNs(), state: domain.ArrowStateRunning, exec: &run}
			},
		},
		{
			name: "while it was being stopped",
			savedAsOf: func(run domainRuntime.Execution) setRuntimeStateCmd {
				stop := &domainRuntime.Execution{ID: "stop", Method: domain.MethodStop, Stopping: &run}
				return setRuntimeStateCmd{ns: testNs(), state: domain.ArrowStateStopping, exec: stop}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, home := context.Background(), t.TempDir()
			steps := map[string]domainStep.StepList{
				domain.MethodExecute: runStep("sleep 300"),
				domain.MethodStop:    signalStep(domainStep.SignalKindKill),
			}
			former := startProgramCore(t, home, steps)
			run := former.run(t)
			require.NoError(t, former.Shutdown(ctx))

			core := startProgramCore(t, home, steps)
			_, err := core.runtimes.Send(ctx, tc.savedAsOf(run))
			require.NoError(t, err)
			core.Start(ctx)
			resumed, err := core.GetRuntime(ctx, testNs())
			require.NoError(t, err)
			assert.Equal(t, domain.ArrowStateRunning, resumed.State)
			assert.Equal(t, run.PID, resumed.Execution.PID)

			require.NoError(t, core.BeginStop(ctx, testNs()))
			stopped := <-core.ended
			assert.Equal(t, domain.ArrowStateReady, stopped.State)
			assert.Equal(t, domain.MethodStop, stopped.LastReturn.Method)
			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, stopped.LastReturn.Outcome)
		})
	}
}

func TestProgram_EndedWhileNoCoreRan_LeavesTheArrowReady(
	t *testing.T,
) {
	ctx, home := context.Background(), t.TempDir()
	steps := map[string]domainStep.StepList{domain.MethodExecute: runStep("sleep 300")}
	former := startProgramCore(t, home, steps)
	run := former.run(t)
	require.NoError(t, former.Shutdown(ctx))
	require.NoError(t, syscall.Kill(-run.PID, syscall.SIGKILL))

	core := startProgramCore(t, home, steps)
	core.Start(ctx)

	ended := <-core.ended
	assert.Equal(t, domain.ArrowStateReady, ended.State)
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, ended.LastReturn.Outcome)
}

func TestProgram_ItsCoreShutsDownDuringAStop_StaysTheArrowsProgram(
	t *testing.T,
) {
	ctx, home := context.Background(), t.TempDir()
	core := startProgramCore(t, home, map[string]domainStep.StepList{
		domain.MethodExecute: runStep("sleep 300"),
		domain.MethodStop:    runStep("sleep 300"),
	})
	run := core.run(t)
	require.NoError(t, core.BeginStop(ctx, testNs()))
	<-core.recorded

	require.NoError(t, core.Shutdown(ctx))

	next := startProgramCore(t, home, nil)
	saved, err := next.GetRuntime(ctx, testNs())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateRunning, saved.State)
	assert.Equal(t, run.PID, saved.Execution.PID)
}
