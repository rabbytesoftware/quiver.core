package runtimeinternal_test

import (
	"context"
	"testing"
	"time"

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
) {
	t.Helper()
	row := rowOf(domain.ArrowStateRunning, method, 0, steps)
	row.Execution.StartedAt = time.Time{}
	begunWith(t, hooks, w, row)
}

func begunWith(
	t *testing.T,
	hooks runtimeinternal.CatalogHooks,
	w wizard.Wizard,
	row domainRuntime.ArrowRuntime,
) {
	t.Helper()
	ax := newTestAsynxRuntime(t)
	require.NoError(t, runtimeinternal.RegisterReactions(ax, hooks, w))
	_, err := ax.SendWait(t.Context(), begunRow{seededRow{row: row}})
	require.NoError(t, err)
	ax.WaitPublish()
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

func TestOnBegun_CoreIsAlreadyStopping_ClosesThePrintoutOnly(
	t *testing.T,
) {
	drains := shutdown.NewGroup()
	require.NoError(t, drains.Stop(t.Context()))
	out := &prints{calls: make(chan string, 2)}

	begun(t, runtimeinternal.CatalogHooks{Drains: drains, Printout: out},
		startsOnly(newFakeExecution("")), domain.MethodInstall, plainSteps())

	close(out.calls)
	var calls []string
	for call := range out.calls {
		calls = append(calls, call)
	}
	assert.Equal(t, []string{"open _install run-1", "close _install run-1"}, calls)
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

func TestOnBegun_CoreStops_LeavesARunThatOutlivesIt(
	t *testing.T,
) {
	drains, run := shutdown.NewGroup(), newFakeExecution("")
	defer run.close()
	begun(t, runtimeinternal.CatalogHooks{Drains: drains}, startsOnly(run), domain.MethodExecute, plainSteps())

	assert.NoError(t, drains.Stop(t.Context()))
}
