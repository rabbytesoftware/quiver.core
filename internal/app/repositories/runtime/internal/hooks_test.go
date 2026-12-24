package runtimeinternal_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestOnSideChanged_HearsTheRunBesideAndNobodyElseDoes(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	hooks := runtimeinternal.NewHooks(ax)
	var sides []domainRuntime.ArrowRuntime
	others := 0
	require.NoError(t, hooks.OnSideChanged(func(
		_ context.Context,
		rt domainRuntime.ArrowRuntime,
	) {
		sides = append(sides, rt)
	}))
	count := func(
		context.Context,
		domainRuntime.ArrowRuntime,
	) {
		others++
	}
	require.NoError(t, hooks.OnRuntimeBegun(count))
	require.NoError(t, hooks.OnRuntimeEnded(count))
	require.NoError(t, hooks.OnRuntimeStepAdvanced(count))
	row := rowOf(domain.ArrowStateRunning, domain.MethodExecute, arrowPID, plainSteps())
	_, err := ax.SendWait(t.Context(), seededRow{row: row})
	require.NoError(t, err)
	step := domainStep.NewRunStep("Back up", "backup.sh", false, "", true)

	_, begun := ax.SendWait(t.Context(), side.Begin{
		Namespace: testNs(), ExecutionID: "side-1", Method: "backup", Steps: []domainStep.Step{step},
	})
	_, advanced := ax.SendWait(t.Context(), side.Advance{
		Namespace: testNs(), ExecutionID: "side-1", ToStatus: domainRuntime.StepStatusCompleted,
	})
	_, ended := ax.SendWait(t.Context(), side.End{
		Namespace: testNs(), ExecutionID: "side-1", Outcome: domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, begun)
	require.NoError(t, advanced)
	require.NoError(t, ended)
	ax.WaitPublish()

	require.Len(t, sides, 3)
	assert.Equal(t, domainRuntime.StepStatusPending, sides[0].SideRun.Steps[0].Status)
	assert.Equal(t, domainRuntime.StepStatusCompleted, sides[1].SideRun.Steps[0].Status)
	assert.Nil(t, sides[2].SideRun)
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, sides[2].LastSideReturn.Outcome)
	assert.Zero(t, others)
}

type emitNamedCmd struct {
	ns        domain.Namespace
	eventName string
}

func (c emitNamedCmd) AggregateID() string { return c.ns.String() }

func (c emitNamedCmd) EventName() string { return c.eventName }

func (c emitNamedCmd) ShouldSnapshot() bool { return false }

func (c emitNamedCmd) Validate(
	_ *domainRuntime.ArrowRuntime,
) error {
	return nil
}

func (c emitNamedCmd) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	if current != nil {
		return *current
	}
	return domainRuntime.ArrowRuntime{Ref: c.ns}
}

func TestHooks_CallBackWithTheRuntimeOfTheirEvent(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		topic    string
		register func(h runtimeinternal.Hooks, fn func(ctx context.Context, rt domainRuntime.ArrowRuntime)) error
	}{
		{name: "OnRuntimeEnded", topic: "runtime.ended.", register: runtimeinternal.Hooks.OnRuntimeEnded},
		{name: "OnRuntimeEndedDurable", topic: "runtime.ended.", register: runtimeinternal.Hooks.OnRuntimeEndedDurable},
		{name: "OnRuntimeBegun", topic: "runtime.begun.", register: runtimeinternal.Hooks.OnRuntimeBegun},
		{name: "OnRuntimeRecovered", topic: "runtime.recovered.", register: runtimeinternal.Hooks.OnRuntimeRecovered},
		{name: "OnRuntimeDetached", topic: "runtime.detached.", register: runtimeinternal.Hooks.OnRuntimeDetached},
		{name: "OnRuntimePIDRecorded", topic: "runtime.pid_recorded.", register: runtimeinternal.Hooks.OnRuntimePIDRecorded},
		{name: "OnRuntimeSurfaceSet", topic: "runtime.surface_set.", register: runtimeinternal.Hooks.OnRuntimeSurfaceSet},
		{name: "OnRuntimeOutdated", topic: "runtime.outdated.", register: runtimeinternal.Hooks.OnRuntimeOutdated},
		{name: "OnRuntimeOutdatedCleared", topic: "runtime.outdated_cleared.", register: runtimeinternal.Hooks.OnRuntimeOutdatedCleared},
		{name: "OnRuntimeStepAdvanced", topic: "runtime.step_advanced.", register: runtimeinternal.Hooks.OnRuntimeStepAdvanced},
		{name: "OnRuntimeInherited", topic: "runtime.inherited.", register: runtimeinternal.Hooks.OnRuntimeInherited},
		{name: "OnRuntimePreinstalled", topic: "runtime.preinstalled.", register: runtimeinternal.Hooks.OnRuntimePreinstalled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			axRuntime := newTestAsynxRuntimeForHooks(t)
			ns := domain.Namespace("github.com/user/repo@v1.0.0")
			called := make(chan domainRuntime.ArrowRuntime, 1)
			require.NoError(t, tc.register(runtimeinternal.NewHooks(axRuntime), sendTo(called)))

			_, err := axRuntime.Send(context.Background(), emitNamedCmd{ns: ns, eventName: tc.topic + ns.String()})
			require.NoError(t, err)

			assert.Equal(t, ns, (<-called).Ref)
		})
	}
}

func sendTo(
	called chan<- domainRuntime.ArrowRuntime,
) func(context.Context, domainRuntime.ArrowRuntime) {
	return func(
		_ context.Context,
		rt domainRuntime.ArrowRuntime,
	) {
		called <- rt
	}
}
