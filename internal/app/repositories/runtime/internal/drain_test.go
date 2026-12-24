package runtimeinternal_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type fakeExecution struct {
	events  chan wizard.Event
	done    chan struct{}
	outcome domainRuntime.ExecutionOutcome
	left    *domainRuntime.Process
}

func newFakeExecution(
	outcome domainRuntime.ExecutionOutcome,
) *fakeExecution {
	return &fakeExecution{
		events:  make(chan wizard.Event, 16),
		done:    make(chan struct{}),
		outcome: outcome,
	}
}

func (e *fakeExecution) Events() <-chan wizard.Event             { return e.events }
func (e *fakeExecution) Done() <-chan struct{}                   { return e.done }
func (e *fakeExecution) Outcome() domainRuntime.ExecutionOutcome { return e.outcome }
func (e *fakeExecution) Left() *domainRuntime.Process            { return e.left }

func (e *fakeExecution) emit(
	evt wizard.Event,
) {
	e.events <- evt
}

func (e *fakeExecution) close() {
	close(e.events)
	close(e.done)
}

const testExecutionID = "exec-1"

func newTestAsynxRuntimeForHooks(
	t *testing.T,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func testStep() domainStep.Step {
	return domainStep.NewRunStep("test step", "echo hi", false, "", true)
}

func seedRunningRuntimeForHooks(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := ax.Send(context.Background(), commands.BeginInstall{Namespace: ns})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.EndExecution{
		Namespace: ns,
		Outcome:   domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.BeginExecution{
		Namespace:   ns,
		ExecutionID: testExecutionID,
		Method:      domain.MethodExecute,
		Steps:       domainStep.StepList{testStep()},
	})
	require.NoError(t, err)
}

func seedInstallingRuntimeForHooks(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := ax.Send(context.Background(), commands.BeginInstall{
		Namespace:   ns,
		ExecutionID: testExecutionID,
		Steps:       domainStep.StepList{testStep()},
	})
	require.NoError(t, err)
}

func seedUninstallingRuntimeForHooks(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) {
	t.Helper()
	_, err := ax.Send(context.Background(), commands.BeginInstall{Namespace: ns})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.EndExecution{
		Namespace: ns,
		Outcome:   domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, err)
	_, err = ax.Send(context.Background(), commands.BeginUninstall{
		Namespace:   ns,
		ExecutionID: testExecutionID,
		Steps:       domainStep.StepList{testStep()},
	})
	require.NoError(t, err)
}

func noopMarkInstalled(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	return nil
}

func noopMarkUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return nil
}

func noopMarkLastUsed(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	return nil
}

func TestDrainExecution_StepStarted_SendsAdvanceStepRunning(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)

	seedRunningRuntimeForHooks(t, axRuntime, ns)

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.emit(wizard.Event{Kind: wizard.EventKindStepStarted, StepIndex: 0})
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestDrainExecution_PIDEvent_SendsRecordPID(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)

	seedRunningRuntimeForHooks(t, axRuntime, ns)

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.emit(wizard.Event{Kind: wizard.EventKindPID, Process: started(42)})
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestDrain_ProgramsThatPrint_AreNotedWithTheOutput(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	for name, executionID := range map[string]string{"the run goes on": testExecutionID, "another run took its place": "another"} {
		t.Run(name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntimeForHooks(t)
			seedRunningRuntimeForHooks(t, ax, ns)
			exec, out := newFakeExecution(domainRuntime.ExecutionOutcomeFailed), &prints{calls: make(chan string, 2)}
			exec.emit(wizard.Event{Kind: wizard.EventKindPID, Process: started(42)})
			exec.emit(wizard.Event{Kind: wizard.EventKindLeft, Left: []domainRuntime.ProcessID{program(43)}})
			exec.close()

			runtimeinternal.DrainEvents(t.Context(), exec, ns.String(), executionID, runtimeinternal.CatalogHooks{Printout: out}, ax)

			close(out.calls)
			assert.Equal(t, fmt.Sprint("writers  ", executionID, " ", []domainRuntime.ProcessID{program(42)}), <-out.calls)
			assert.Equal(t, fmt.Sprint("writers  ", executionID, " ", []domainRuntime.ProcessID{program(43)}), <-out.calls)
		})
	}
}

func TestDrainExecution_InstallSuccess_CallsMarkInstalled(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedInstallingRuntimeForHooks(t, axRuntime, ns)

	var markInstalledCalled atomic.Bool
	markInstalled := func(
		ctx context.Context,
		nsArg domain.Namespace,
		at time.Time,
	) error {
		markInstalledCalled.Store(true)
		return nil
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodInstall, markInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()

	assert.True(t, markInstalledCalled.Load())
}

func TestDrainExecution_InstallSuccess_StampsTheFullNamespace(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ns   domain.Namespace
	}{
		{
			name: "tag",
			ns:   domain.Namespace("github.com/user/repo@v1.0.0"),
		},
		{
			name: "default branch",
			ns:   domain.Namespace("github.com/user/repo@master"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			axRuntime := newTestAsynxRuntimeForHooks(t)
			seedInstallingRuntimeForHooks(t, axRuntime, tc.ns)

			got := &stamp{}

			exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
			exec.close()

			runtimeinternal.DrainExecution(
				context.Background(), exec, tc.ns.String(), testExecutionID, domain.MethodInstall, got.mark, noopMarkUninstalled, noopMarkLastUsed, axRuntime,
			)
			axRuntime.WaitPublish()

			assert.Equal(t, tc.ns, got.ns)
			assert.False(t, got.at.IsZero())
		})
	}
}

type stamp struct {
	ns domain.Namespace
	at time.Time
}

func (s *stamp) mark(
	_ context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	s.ns, s.at = ns, at
	return nil
}

func TestDrainExecution_NonInstallMethod_DoesNotCallMarkInstalled(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)

	var markInstalledCalled atomic.Bool
	markInstalled := func(
		ctx context.Context,
		nsArg domain.Namespace,
		at time.Time,
	) error {
		markInstalledCalled.Store(true)
		return nil
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, markInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()

	assert.False(t, markInstalledCalled.Load())
}

func TestDrainExecution_InstallFailed_DoesNotCallMarkInstalled(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedInstallingRuntimeForHooks(t, axRuntime, ns)

	var markInstalledCalled atomic.Bool
	markInstalled := func(
		ctx context.Context,
		nsArg domain.Namespace,
		at time.Time,
	) error {
		markInstalledCalled.Store(true)
		return nil
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodInstall, markInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()

	assert.False(t, markInstalledCalled.Load())
}

func TestDrainExecution_AlwaysSendsEndExecution(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
	assert.NotNil(t, got.LastReturn)
	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, got.LastReturn.Outcome)
}

func TestDrainExecution_StepCompleted_SendsAdvanceStepCompleted(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.emit(wizard.Event{Kind: wizard.EventKindStepCompleted, StepIndex: 0})
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestDrainExecution_StepCompletedWithNote_RecordsTheNote(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.emit(wizard.Event{Kind: wizard.EventKindStepCompleted, StepIndex: 0, Note: "nothing exposed: no executable found"})
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	require.NotNil(t, got.LastReturn)
	require.Len(t, got.LastReturn.Steps, 1)
	assert.Equal(t, domainRuntime.StepStatusCompleted, got.LastReturn.Steps[0].Status)
	require.NotNil(t, got.LastReturn.Steps[0].Note)
	assert.Equal(t, "nothing exposed: no executable found", *got.LastReturn.Steps[0].Note)
}

func TestDrainExecution_StepFailed_SendsAdvanceStepFailed(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	testErr := assert.AnError
	exec.emit(wizard.Event{Kind: wizard.EventKindStepFailed, StepIndex: 0, Err: testErr})
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func TestSendStep_SendError_NoopAndLogged(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/sendstep@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)
	_ = axRuntime.Shutdown(context.Background())

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.emit(wizard.Event{Kind: wizard.EventKindStepStarted, StepIndex: 0})
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
}

func TestSendPID_SendError_NoopAndLogged(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/sendpid@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)
	_ = axRuntime.Shutdown(context.Background())

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.emit(wizard.Event{Kind: wizard.EventKindPID, Process: started(42)})
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
}

func TestSendEndExecution_SendError_NoopAndLogged(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/sendend@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)
	_ = axRuntime.Shutdown(context.Background())

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute, noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
}

func TestDrainExecution_InstallSuccess_MarkInstalledError_NoopAndLogged(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/markinst@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedInstallingRuntimeForHooks(t, axRuntime, ns)

	markInstalled := func(
		ctx context.Context,
		nsArg domain.Namespace,
		at time.Time,
	) error {
		return assert.AnError
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(context.Background(), exec, ns.String(), testExecutionID, domain.MethodInstall, markInstalled, noopMarkUninstalled, noopMarkLastUsed, axRuntime)
	axRuntime.WaitPublish()
}

func TestDrainExecution_UninstallSuccess_CallsMarkUninstalled(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedUninstallingRuntimeForHooks(t, axRuntime, ns)

	var mu sync.Mutex
	var gotNs domain.Namespace
	var calls int
	markUninstalled := func(
		_ context.Context,
		nsArg domain.Namespace,
	) error {
		mu.Lock()
		defer mu.Unlock()
		calls++
		gotNs = nsArg
		return nil
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(
		context.Background(), exec, ns.String(), testExecutionID, domain.MethodUninstall,
		noopMarkInstalled, markUninstalled, noopMarkLastUsed, axRuntime,
	)
	axRuntime.WaitPublish()

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 1, calls, "a successful uninstall clears the installed ref exactly once")
	assert.Equal(t, ns, gotNs)
}

func TestDrainExecution_UninstallFailed_DoesNotCallMarkUninstalled(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedUninstallingRuntimeForHooks(t, axRuntime, ns)

	var called atomic.Bool
	markUninstalled := func(
		_ context.Context,
		_ domain.Namespace,
	) error {
		called.Store(true)
		return nil
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	exec.close()

	runtimeinternal.DrainExecution(
		context.Background(), exec, ns.String(), testExecutionID, domain.MethodUninstall,
		noopMarkInstalled, markUninstalled, noopMarkLastUsed, axRuntime,
	)
	axRuntime.WaitPublish()

	assert.False(t, called.Load(), "a failed uninstall leaves the arrow installed")
}

func TestDrainExecution_NonUninstallMethod_DoesNotCallMarkUninstalled(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)

	var called atomic.Bool
	markUninstalled := func(
		_ context.Context,
		_ domain.Namespace,
	) error {
		called.Store(true)
		return nil
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(
		context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute,
		noopMarkInstalled, markUninstalled, noopMarkLastUsed, axRuntime,
	)
	axRuntime.WaitPublish()

	assert.False(t, called.Load())
}

func TestDrainExecution_UninstallSuccess_MarkUninstalledError_NoopAndLogged(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/markuninst@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedUninstallingRuntimeForHooks(t, axRuntime, ns)

	markUninstalled := func(
		_ context.Context,
		_ domain.Namespace,
	) error {
		return assert.AnError
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(
		context.Background(), exec, ns.String(), testExecutionID, domain.MethodUninstall,
		noopMarkInstalled, markUninstalled, noopMarkLastUsed, axRuntime,
	)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, got.State)
}

func TestDrainExecution_ExecuteSuccess_CallsMarkLastUsed(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)

	var mu sync.Mutex
	var gotNs domain.Namespace
	var gotAt time.Time
	markLastUsed := func(
		_ context.Context,
		ns domain.Namespace,
		at time.Time,
	) error {
		mu.Lock()
		defer mu.Unlock()
		gotNs = ns
		gotAt = at
		return nil
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(
		context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute,
		noopMarkInstalled, noopMarkUninstalled, markLastUsed, axRuntime,
	)
	axRuntime.WaitPublish()

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, ns, gotNs)
	assert.False(t, gotAt.IsZero())
}

func TestDrainExecution_NonExecuteMethod_DoesNotCallMarkLastUsed(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedInstallingRuntimeForHooks(t, axRuntime, ns)

	var called atomic.Bool
	markLastUsed := func(
		_ context.Context,
		_ domain.Namespace,
		_ time.Time,
	) error {
		called.Store(true)
		return nil
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(
		context.Background(), exec, ns.String(), testExecutionID, domain.MethodInstall,
		noopMarkInstalled, noopMarkUninstalled, markLastUsed, axRuntime,
	)
	axRuntime.WaitPublish()

	assert.False(t, called.Load())
}

func TestDrainExecution_ExecuteFailed_DoesNotCallMarkLastUsed(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)

	var called atomic.Bool
	markLastUsed := func(
		_ context.Context,
		_ domain.Namespace,
		_ time.Time,
	) error {
		called.Store(true)
		return nil
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	exec.close()

	runtimeinternal.DrainExecution(
		context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute,
		noopMarkInstalled, noopMarkUninstalled, markLastUsed, axRuntime,
	)
	axRuntime.WaitPublish()

	assert.False(t, called.Load(), "a failed run must not stamp last-used")
}

func TestDrainExecution_ExecuteSuccess_MarkLastUsedError_NoopAndLogged(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/marklastused@v1.0.0")
	axRuntime := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, axRuntime, ns)

	markLastUsed := func(
		_ context.Context,
		_ domain.Namespace,
		_ time.Time,
	) error {
		return assert.AnError
	}

	exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	exec.close()

	runtimeinternal.DrainExecution(
		context.Background(), exec, ns.String(), testExecutionID, domain.MethodExecute,
		noopMarkInstalled, noopMarkUninstalled, markLastUsed, axRuntime,
	)
	axRuntime.WaitPublish()

	got, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
}

func stoppedAndGoingOn(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	stopID string,
	left *domainRuntime.Process,
	hooks runtimeinternal.CatalogHooks,
	w wizard.Wizard,
) domainRuntime.ArrowRuntime {
	t.Helper()
	stop := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	stop.left = left
	stop.emit(wizard.Event{Kind: wizard.EventKindStepFailed, Err: assert.AnError})
	stop.close()
	runtimeinternal.SuperviseExecution(t.Context(), stop,
		wizard.RunRequest{Namespace: testNs(), Method: domain.MethodStop}, stopID, hooks, w, ax)
	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	return got
}

func TestDrain_TheStopLeavesTheProgram_ItsRunGoesOn(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	runID, stopID := seedStoppedOverRun(t, ax, testNs())
	closed := 0
	hooks := runtimeinternal.CatalogHooks{Drains: shutdown.NewGroup(), CloseSurface: func(domain.Namespace) { closed++ }}
	left := &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4822), Group: 4821}}

	got := stoppedAndGoingOn(t, ax, stopID, left, hooks, &mocks.Wizard{})

	assert.Equal(t, domain.ArrowStateRunning, got.State)
	assert.Equal(t, runID, got.Execution.ID)
	assert.Equal(t, left, got.Process)
	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, got.LastReturn.Outcome)
	assert.Equal(t, assert.AnError.Error(), *got.LastReturn.Steps[0].Error)
	assert.Zero(t, closed)

	run := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	run.close()
	hooks.MarkLastUsed = noopMarkLastUsed
	runtimeinternal.DrainExecutionWithHooks(t.Context(), run, testNs().String(), runID, domain.MethodExecute, hooks, ax)

	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
	assert.Equal(t, runID, got.LastReturn.ExecutionID)
	assert.Equal(t, 1, closed)
}

func TestDrain_TheStopLeavesAProgramNobodyRuns_FollowsIt(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	runID, stopID := seedStoppedOverRun(t, ax, testNs())
	over := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	over.close()
	drains, out := shutdown.NewGroup(), &prints{calls: make(chan string, 2)}
	hooks := runtimeinternal.CatalogHooks{Drains: drains, Printout: out}
	runtimeinternal.DrainExecutionWithHooks(t.Context(), over, testNs().String(), runID, domain.MethodExecute, hooks, ax)
	followed := newFakeExecution(domainRuntime.ExecutionOutcomeUnknown)
	left := &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4822), Group: 4821}}
	w := &mocks.Wizard{AttachFn: func(
		_ context.Context,
		process domainRuntime.Process,
	) wizard.Execution {
		assert.Equal(t, *left, process)
		return followed
	}}

	got := stoppedAndGoingOn(t, ax, stopID, left, hooks, w)
	assert.Equal(t, domain.ArrowStateRunning, got.State)
	followed.close()

	assert.Equal(t, "resume _execute "+runID, <-out.calls)
	assert.Equal(t, "close _execute "+runID, <-out.calls)
	require.NoError(t, drains.Stop(t.Context()))
	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, got.LastReturn.Outcome)
}

func TestDrain_ItsEndCannotBeRecorded_IsAnErrorOnlyWhenTheRowIsThere(
	t *testing.T,
) {
	tests := map[string]struct {
		runtime func() asynx.Asynx[domainRuntime.ArrowRuntime]
		errors  int
	}{
		"its state went to another name": {func() asynx.Asynx[domainRuntime.ArrowRuntime] { return newTestAsynxRuntime(t) }, 0},
		"the store refuses it": {func() asynx.Asynx[domainRuntime.ArrowRuntime] {
			return withConflicts(newTestRuntime(t), map[string]int{"commands.EndExecution": persistentConflict})
		}, 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			logs := captureLogs(t)
			run := newFakeExecution(domainRuntime.ExecutionOutcomeCancelled)
			run.close()

			runtimeinternal.DrainExecutionWithHooks(t.Context(), run, probeNs.String(), testExecutionID, domain.MethodExecute,
				runtimeinternal.CatalogHooks{Drains: shutdown.NewGroup()}, tt.runtime())

			assert.Equal(t, tt.errors, logs.count("runtime: recording an event failed"))
		})
	}
}
