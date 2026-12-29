package runtimeinternal_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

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

func TestDrain_TheEndOfAStop_IsAnsweredOnceTheRowHasIt(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	_, stopID := seedStoppedOverRun(t, ax, testNs())
	stop, saved := newFakeExecution(domainRuntime.ExecutionOutcomeFailed), make(chan error)
	stop.left = &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4822), Group: 4821}}
	stop.emit(wizard.Event{Kind: wizard.EventKindEnded, Outcome: domainRuntime.ExecutionOutcomeFailed, Saved: saved})
	stop.close()
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		runtimeinternal.SuperviseExecution(context.Background(), stop,
			wizard.RunRequest{Namespace: testNs(), Method: domain.MethodStop}, stopID, runtimeinternal.CatalogHooks{}, &mocks.Wizard{}, ax)
	}()

	require.NoError(t, <-saved)

	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateRunning, got.State)
	<-drained
}

func TestDrain_TheEndOfAStopCannotBeWritten_IsAnsweredWithTheReason(
	t *testing.T,
) {
	ax := newTestAsynxRuntimeForHooks(t)
	_, stopID := seedStoppedOverRun(t, ax, testNs())
	require.NoError(t, ax.Shutdown(t.Context()))
	stop, saved := newFakeExecution(domainRuntime.ExecutionOutcomeFailed), make(chan error, 1)
	stop.emit(wizard.Event{Kind: wizard.EventKindEnded, Outcome: domainRuntime.ExecutionOutcomeFailed, Saved: saved})
	stop.close()

	runtimeinternal.SuperviseExecution(t.Context(), stop,
		wizard.RunRequest{Namespace: testNs(), Method: domain.MethodStop}, stopID, runtimeinternal.CatalogHooks{}, &mocks.Wizard{}, ax)

	assert.Error(t, <-saved)
}

func TestDrain_TheStopLeavesAProgramNobodyRuns_FollowsIt(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	runID, stopID := seedStoppedOverRun(t, ax, testNs())
	over := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	over.close()
	drains := shutdown.NewGroup()
	hooks := runtimeinternal.CatalogHooks{Drains: drains}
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

	require.NoError(t, drains.Stop(t.Context()))
	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateReady, got.State)
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, got.LastReturn.Outcome)
}

func TestDrain_ANumber_IsAnsweredOnceTheRowHasIt(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/repo@v1.0.0")
	tests := map[string]struct {
		executionID string
		want        error
		saved       domainRuntime.ProcessID
	}{
		"its own run":                {testExecutionID, nil, program(42)},
		"another run took its place": {"another", apperrors.ErrExecutionSuperseded, domainRuntime.ProcessID{}},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ax := newTestAsynxRuntimeForHooks(t)
			seedRunningRuntimeForHooks(t, ax, ns)
			exec, saved := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess), make(chan error, 1)
			again := make(chan error, 1)
			exec.emit(wizard.Event{Kind: wizard.EventKindPID, Process: started(42), Saved: saved})
			exec.emit(wizard.Event{Kind: wizard.EventKindPID, Process: started(42), Saved: again})
			exec.close()

			runtimeinternal.DrainEvents(t.Context(), exec, ns.String(), tc.executionID, runtimeinternal.CatalogHooks{}, ax)

			require.ErrorIs(t, <-saved, tc.want)
			require.ErrorIs(t, <-again, tc.want)
			got, err := ax.Get(t.Context(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.saved, got.Execution.ProcessID)
		})
	}
}

func TestDrain_AStepWhoseProgramCouldNotBeEnded_IsRemembered(
	t *testing.T,
) {
	ax := newTestAsynxRuntimeForHooks(t)
	seedInstallingRuntimeForHooks(t, ax, testNs())
	living := started(43)
	exec := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	exec.emit(wizard.Event{Kind: wizard.EventKindPID, Process: started(42)})
	exec.emit(wizard.Event{Kind: wizard.EventKindUnended, Process: living})
	exec.close()

	runtimeinternal.DrainExecution(t.Context(), exec, testNs().String(), testExecutionID, domain.MethodInstall,
		noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, ax)

	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateAbsent, got.State)
	assert.Equal(t, domainRuntime.Processes{living}, got.Unended)
}

func TestDrain_AProgramThatCouldNotBeEnded_IsRememberedDuringAStop(
	t *testing.T,
) {
	ax := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, ax, testNs())
	_, err := ax.SendWait(t.Context(), commands.BeginStop{Namespace: testNs(), ExecutionID: "stop"})
	require.NoError(t, err)
	living := started(43)
	exec := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	exec.emit(wizard.Event{Kind: wizard.EventKindUnended, Process: living})
	exec.close()

	runtimeinternal.DrainExecution(t.Context(), exec, testNs().String(), testExecutionID, domain.MethodExecute,
		noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, ax)

	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateStopping, got.State)
	assert.Equal(t, domainRuntime.Processes{living}, got.Unended)
}

func TestDrain_AProgramThatCouldNotBeEnded_IsRememberedAfterItsRunLeftTheRow(
	t *testing.T,
) {
	ax := newTestAsynxRuntimeForHooks(t)
	seedRunningRuntimeForHooks(t, ax, testNs())
	_, err := ax.SendWait(t.Context(), commands.EndExecution{
		Namespace: testNs(), ExecutionID: testExecutionID, Outcome: domainRuntime.ExecutionOutcomeCancelled,
	})
	require.NoError(t, err)
	before, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	living := started(43)
	exec := newFakeExecution(domainRuntime.ExecutionOutcomeFailed)
	exec.emit(wizard.Event{Kind: wizard.EventKindStepFailed})
	exec.emit(wizard.Event{Kind: wizard.EventKindUnended, Process: living})
	exec.close()

	runtimeinternal.DrainExecution(t.Context(), exec, testNs().String(), testExecutionID, domain.MethodExecute,
		noopMarkInstalled, noopMarkUninstalled, noopMarkLastUsed, ax)

	want := before
	want.Unended = domainRuntime.Processes{living}
	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, want, got)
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
