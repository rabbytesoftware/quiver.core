package runtimeinternal_test

import (
	"context"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type begunRow struct {
	seededRow
}

func (c begunRow) EventName() string {
	return "runtime.begun." + c.row.Ref.String()
}

func begun(
	t *testing.T,
	hooks runtimeinternal.CatalogHooks,
	w wizard.Wizard,
	method string,
	steps []domainRuntime.StepProgress,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	return begunWith(t, hooks, w, rowOf(domain.ArrowStateRunning, method, 0, steps))
}

func begunWith(
	t *testing.T,
	hooks runtimeinternal.CatalogHooks,
	w wizard.Wizard,
	row domainRuntime.ArrowRuntime,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	ax := newTestAsynxRuntime(t)
	require.NoError(t, runtimeinternal.RegisterReactions(ax, hooks, w))
	_, err := ax.SendWait(t.Context(), begunRow{seededRow{row: row}})
	require.NoError(t, err)
	ax.WaitPublish()
	return ax
}

func startsOnly(
	run wizard.Execution,
) *mocks.Wizard {
	return &mocks.Wizard{StartFn: func(
		context.Context,
		wizard.RunRequest,
	) wizard.Execution {
		return run
	}}
}

func startsNothing(
	t *testing.T,
) *mocks.Wizard {
	return &mocks.Wizard{StartFn: func(
		context.Context,
		wizard.RunRequest,
	) wizard.Execution {
		t.Error("a run started")
		return nil
	}}
}

func TestRegisterReactions_StoreIsClosed_Fails(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	require.NoError(t, ax.Shutdown(t.Context()))

	err := runtimeinternal.RegisterReactions(ax, runtimeinternal.CatalogHooks{}, nil)

	assert.ErrorContains(t, err, "runtime.begun subscription")
}

func TestOnBegun_NoExecution_StartsNothing(
	t *testing.T,
) {
	begunWith(t, runtimeinternal.CatalogHooks{}, startsNothing(t), domainRuntime.ArrowRuntime{
		Ref:   testNs(),
		State: domain.ArrowStateRunning,
	})
}

func TestOnBegun_NoWizard_DrainsNothing(
	t *testing.T,
) {
	drains := shutdown.NewGroup()

	begun(t, runtimeinternal.CatalogHooks{Drains: drains}, nil, domain.MethodInstall, plainSteps())

	assert.NoError(t, drains.Stop(t.Context()))
}

func TestOnBegun_AnInstallEnds_MarksItInstalled(
	t *testing.T,
) {
	marked := make(chan domain.Namespace, 1)
	run := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
	run.close()

	begun(t, runtimeinternal.CatalogHooks{
		Drains: shutdown.NewGroup(),
		MarkInstalled: func(
			_ context.Context,
			ns domain.Namespace,
			_ time.Time,
		) error {
			marked <- ns
			return nil
		},
	}, startsOnly(run), domain.MethodInstall, plainSteps())

	assert.Equal(t, testNs(), <-marked)
}

func followedStates(
	t *testing.T,
	run wizard.Execution,
	row domainRuntime.ArrowRuntime,
) <-chan domain.ArrowState {
	t.Helper()
	ax, drains, states := newTestAsynxRuntime(t), shutdown.NewGroup(), make(chan domain.ArrowState, 2)
	hooks := runtimeinternal.CatalogHooks{Drains: drains, MarkLastUsed: noopMarkLastUsed, FollowPorts: func(
		ctx context.Context,
		ns domain.Namespace,
	) {
		row, _ := ax.Get(ctx, ns.String())
		states <- row.State
	}}
	w := startsOnly(run)
	w.AttachFn = func(
		context.Context,
		domainRuntime.Process,
	) wizard.Execution {
		return run
	}
	require.NoError(t, runtimeinternal.RegisterReactions(ax, hooks, w))
	t.Cleanup(func() { _ = drains.Stop(context.Background()) })
	_, err := ax.SendWait(t.Context(), begunRow{seededRow{row: row}})
	require.NoError(t, err)
	return states
}

func TestOnBegun_ThePortsAreFollowedAtTheStartAndAtTheEnd(
	t *testing.T,
) {
	tests := map[string]domainRuntime.ArrowRuntime{
		"started": rowOf(domain.ArrowStateRunning, domain.MethodExecute, 0, plainSteps()),
		"adopted": rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps()),
	}
	for name, row := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			run := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
			states := followedStates(t, run, row)

			assert.Equal(t, domain.ArrowStateRunning, <-states)
			run.close()

			assert.Equal(t, domain.ArrowStateReady, <-states)
		})
	}
}

func (p *prints) countAtTheEnd(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
) <-chan int {
	t.Helper()
	ended := make(chan int, 1)
	_, err := ax.Subscribe(asynx.Topic("runtime.ended.*"), func(
		context.Context,
		asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		ended <- len(p.calls)
	})
	require.NoError(t, err)
	return ended
}

func (p *prints) all() (calls []string) {
	close(p.calls)
	for call := range p.calls {
		calls = append(calls, call)
	}
	return calls
}

func TestOnBegun_TheRunEnds_ItsOutputIsClosedFirst(
	t *testing.T,
) {
	tests := map[string]struct {
		method  string
		outcome domainRuntime.ExecutionOutcome
		want    []string
	}{
		"an install":         {domain.MethodInstall, domainRuntime.ExecutionOutcomeFailed, []string{"open _install run-1", "close _install run-1"}},
		"an uninstall":       {domain.MethodUninstall, domainRuntime.ExecutionOutcomeSuccess, []string{"open _uninstall run-1", "close _uninstall run-1", "remove"}},
		"a failed uninstall": {domain.MethodUninstall, domainRuntime.ExecutionOutcomeFailed, []string{"open _uninstall run-1", "close _uninstall run-1"}},
	}
	for name, tt := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			out := &prints{calls: make(chan string, 3)}
			run := newFakeExecution(tt.outcome)
			ax := begun(t, runtimeinternal.CatalogHooks{Drains: shutdown.NewGroup(), Printout: out, MarkUninstalled: noopMarkUninstalled},
				startsOnly(run), tt.method, plainSteps())
			ended := out.countAtTheEnd(t, ax)

			run.close()

			require.Equal(t, len(tt.want), <-ended)
			assert.Equal(t, tt.want, out.all())
		})
	}
}

func TestOnBegun_CoreIsAlreadyStopping_ClosesThePrintoutOnly(
	t *testing.T,
) {
	drains := shutdown.NewGroup()
	require.NoError(t, drains.Stop(t.Context()))
	out := &prints{calls: make(chan string, 2)}
	run := newFakeExecution("")
	run.close()

	begun(t, runtimeinternal.CatalogHooks{Drains: drains, Printout: out}, startsOnly(run), domain.MethodInstall, plainSteps())

	assert.Equal(t, []string{"open _install run-1", "close _install run-1"}, out.all())
}

func TestOnBegun_CoreStops_WaitsForARunThatEndsWithIt(
	t *testing.T,
) {
	tests := map[string]struct {
		method string
		steps  []domainRuntime.StepProgress
	}{
		"a one-shot method":    {domain.MethodInstall, plainSteps()},
		"a run with a surface": {domain.MethodExecute, windowSteps()},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			drains, run := shutdown.NewGroup(), newFakeExecution("")
			begun(t, runtimeinternal.CatalogHooks{Drains: drains}, startsOnly(run), tt.method, tt.steps)
			spent, cancel := context.WithCancel(t.Context())
			cancel()

			assert.ErrorIs(t, drains.Stop(spent), context.Canceled)

			run.close()
			assert.NoError(t, drains.Stop(t.Context()))
		})
	}
}

func TestOnBegun_RunGoesOnWithoutCore_KeepsItsOutputOpen(
	t *testing.T,
) {
	stopped := shutdown.NewGroup()
	require.NoError(t, stopped.Stop(t.Context()))
	tests := map[string]shutdown.Group{
		"started while Core was stopping": stopped,
		"already followed":                shutdown.NewGroup(),
	}
	for name, drains := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			out := &prints{calls: make(chan string, 2)}
			begun(t, runtimeinternal.CatalogHooks{Drains: drains, Printout: out},
				startsOnly(newFakeExecution("")), domain.MethodExecute, plainSteps())

			require.NoError(t, drains.Stop(t.Context()))

			assert.Equal(t, "open _execute run-1", <-out.calls)
			assert.Empty(t, out.calls)
		})
	}
}

func TestOnBegun_CoreStops_RecordsWhatHasAlreadyHappened(
	t *testing.T,
) {
	drains, run := shutdown.NewGroup(), newFakeExecution("")
	run.emit(wizard.Event{Kind: wizard.EventKindPID, Process: started(4821)})
	ax := begun(t, runtimeinternal.CatalogHooks{Drains: drains}, startsOnly(run), domain.MethodExecute, plainSteps())

	require.NoError(t, drains.Stop(t.Context()))

	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, new(started(4821)), got.Process)
}

func TestOnBegun_CoreStops_LeavesARunThatOutlivesIt(
	t *testing.T,
) {
	drains, run := shutdown.NewGroup(), newFakeExecution("")
	ax := begun(t, runtimeinternal.CatalogHooks{Drains: drains}, startsOnly(run), domain.MethodExecute, plainSteps())
	before, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)

	require.NoError(t, drains.Stop(t.Context()))
	run.emit(wizard.Event{Kind: wizard.EventKindPID, Process: started(4821)})
	run.close()

	ax.WaitPublish()
	after, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, before, after)
}
