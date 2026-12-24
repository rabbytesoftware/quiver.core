package runtimeinternal_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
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

	_, begun := ax.SendWait(t.Context(), commands.BeginSide{
		Namespace: testNs(), ExecutionID: "side-1", Method: "backup", Steps: []domainStep.Step{step},
	})
	_, advanced := ax.SendWait(t.Context(), commands.AdvanceSideStep{
		Namespace: testNs(), ExecutionID: "side-1", ToStatus: domainRuntime.StepStatusCompleted,
	})
	_, ended := ax.SendWait(t.Context(), commands.EndSide{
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
