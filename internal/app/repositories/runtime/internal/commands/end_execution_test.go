package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestEndExecution_TheReturnRemembersItsJob(
	t *testing.T,
) {
	ax := buildAsynx(t)
	_, err := ax.Send(t.Context(), commands.BeginInstall{Namespace: testNs(), ExecutionID: "exec-1", JobID: "job-1", Holding: "/held"})
	require.NoError(t, err)

	_, err = ax.Send(t.Context(), commands.EndExecution{
		Namespace: testNs(), ExecutionID: "exec-1", Outcome: domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, err)

	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domainRuntime.ArrowRuntime{
		Ref:   testNs(),
		State: domain.ArrowStateReady,
		LastReturn: &domainRuntime.Return{
			ExecutionID: "exec-1", Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeSuccess,
			Steps: []domainRuntime.StepProgress{}, JobID: "job-1",
		},
	}, got)
}
