package runtimeinternal_test

import (
	"context"
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestBegunBeside_IsHandedToTheWizardWithTheArrowsProgram(
	t *testing.T,
) {
	ns, axRuntime := testNs(), newTestAsynxRuntime(t)
	for _, cmd := range []asynxModels.Command[domainRuntime.ArrowRuntime]{
		runtimecmds.BeginInstall{Namespace: ns, ExecutionID: "install"},
		runtimecmds.EndExecution{Namespace: ns, ExecutionID: "install", Outcome: domainRuntime.ExecutionOutcomeSuccess},
		runtimecmds.BeginExecution{Namespace: ns, ExecutionID: "own", Method: domain.MethodExecute},
		runtimecmds.RecordPID{Namespace: ns, ExecutionID: "own", PID: 42},
	} {
		_, err := axRuntime.Send(context.Background(), cmd)
		require.NoError(t, err)
	}
	axRuntime.WaitPublish()
	asked := make(chan wizardPkg.RunRequest, 1)
	drained := make(chan bool, 1)
	w := &mocks.Wizard{StartFn: func(_ context.Context, req wizardPkg.RunRequest) wizardPkg.Execution {
		asked <- req
		exec := newFakeExecution(domainRuntime.ExecutionOutcomeSuccess)
		exec.close()
		return exec
	}}
	waitsForIt := make(chan bool, 1)
	require.NoError(t, runtimeinternal.RegisterReactions(axRuntime, runtimeinternal.CatalogHooks{}, w, func(endsWithCore bool) (func(), bool) {
		waitsForIt <- endsWithCore
		return func() { drained <- true }, true
	}))

	_, err := axRuntime.Send(context.Background(), runtimecmds.BeginBeside{
		Namespace: ns, ExecutionID: "beside", Method: "reload", AvailableIn: []domain.ArrowState{domain.ArrowStateRunning},
	})
	require.NoError(t, err)
	<-drained

	req := <-asked
	assert.Equal(t, "beside", req.ID)
	assert.Equal(t, "own", req.Beside)
	assert.Equal(t, "reload", req.Method)
	assert.Equal(t, 42, req.PID)
	assert.True(t, <-waitsForIt)
	row, err := axRuntime.Get(context.Background(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateRunning, row.State)
	assert.Nil(t, row.Execution.Beside)
	assert.Equal(t, "reload", row.LastReturn.Method)
}
