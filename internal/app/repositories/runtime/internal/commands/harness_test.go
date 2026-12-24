package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func program(
	pid int,
) domainRuntime.ProcessID {
	return domainRuntime.ProcessID{PID: pid, Birth: "1"}
}

func started(
	pid int,
) domainRuntime.Process {
	return domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(pid), Group: pid}}
}

func busyRow(
	state domain.ArrowState,
	method string,
) domainRuntime.ArrowRuntime {
	row := domainRuntime.ArrowRuntime{
		Ref:            testNs(),
		State:          state,
		LastReturn:     &domainRuntime.Return{ExecutionID: "before", Method: domain.MethodExecute},
		SideRun:        &domainRuntime.Execution{ID: "side", Method: "backup", Steps: shellSteps(), Family: domainRuntime.Family{ProcessID: program(50)}},
		LastSideReturn: &domainRuntime.Return{ExecutionID: "side-before", Method: "backup"},
		Process:        &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4821)}},
	}
	if method != "" {
		row.Execution = &domainRuntime.Execution{ID: "main", Method: method, Steps: shellSteps(), Family: domainRuntime.Family{ProcessID: program(4821)}}
	}
	return row
}

func shellSteps() []domainRuntime.StepProgress {
	return []domainRuntime.StepProgress{{Step: domainStep.NewRunStep("Go", "go", false, "", true), Status: domainRuntime.StepStatusPending}}
}

func withSurface(
	row domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	row.Execution.Surface = &domainRuntime.Surface{Mode: "bridge"}
	return row
}

func isMethodRunning(
	err error,
	method string,
) bool {
	code, _, detail := apperrors.Describe(err)
	return code == "method_running" && detail["method"] == method
}

func heldProcess() *domainRuntime.Process {
	return &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4821)}}
}

func assertCarriesTheRunBeside(
	t *testing.T,
	row domainRuntime.ArrowRuntime,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
	process *domainRuntime.Process,
) {
	t.Helper()

	got := cmd.EmitEvent(&row)

	assert.Equal(t, row.SideRun, got.SideRun)
	assert.Equal(t, row.LastSideReturn, got.LastSideReturn)
	assert.Equal(t, process, got.Process)
	assert.Equal(t, row.Ref, got.Ref)
}

func assertRefusedAsMethodRunning(
	t *testing.T,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) {
	t.Helper()
	row := busyRow(domain.ArrowStateReady, "")

	err := cmd.Validate(&row)

	require.ErrorIs(t, err, asynxModels.ErrValidation)
	assert.True(t, isMethodRunning(err, "backup"))
}
