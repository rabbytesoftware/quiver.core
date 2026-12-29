//go:build darwin || linux

package runtime_test

import (
	"context"
	"path/filepath"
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
	recorded chan domainRuntime.ArrowRuntime
	ended    chan domainRuntime.ArrowRuntime
}

func startProgramCore(
	t *testing.T,
	home string,
	steps map[string]domainStep.Step,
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
	wizard, err := wizardPkg.New(nil, 0, wizardPkg.WithSandboxHome(home))
	require.NoError(t, err)

	assembler := &runtimeMocks.MockAssembler{AssembleFn: func(
		_ context.Context,
		_ domain.Namespace,
		method string,
		_ map[string]string,
	) (runtime.ResolvedExecution, error) {
		return runtime.ResolvedExecution{WorkDir: home, Steps: domainStep.StepList{steps[method]}}, nil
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
) domainStep.Step {
	return domainStep.NewRunStep("run", command, false, "", true)
}

func signalStep(
	kind domainStep.SignalKind,
) domainStep.Step {
	return domainStep.NewSignalStep("stop", kind, "", false)
}

func TestProgram_ItsStartIsSavedBesideThePID(
	t *testing.T,
) {
	home := t.TempDir()
	core := startProgramCore(t, home, map[string]domainStep.Step{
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
