package dto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestArrowRuntimeDTOFrom(t *testing.T) {
	rt := domainRuntime.ArrowRuntime{
		Ref:   "github.com/user/repo",
		State: domain.ArrowStateRunning,
	}
	d := dto.ArrowRuntimeDTOFrom(rt)
	assert.Equal(t, "github.com/user/repo", d.Namespace)
	assert.Equal(t, "running", d.State)
	assert.Nil(t, d.ActiveRun)
	assert.Nil(t, d.LastReturn)
}

func TestArrowRuntimeDTOFrom_WithActiveRun(t *testing.T) {
	rt := domainRuntime.ArrowRuntime{
		Ref:   "github.com/user/repo",
		State: domain.ArrowStateRunning,
		Execution: &domainRuntime.Execution{
			Method:    "run",
			Variables: map[string]string{"KEY": "val"},
		},
	}
	d := dto.ArrowRuntimeDTOFrom(rt)
	require.NotNil(t, d.ActiveRun)
	assert.Equal(t, "run", d.ActiveRun.Method)
}

func runOf(
	method string,
	pid int,
	title string,
) *domainRuntime.Execution {
	return &domainRuntime.Execution{Method: method, Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: pid}}, Steps: []domainRuntime.StepProgress{
		stepOf(title, domainRuntime.StepStatusRunning),
	}}
}

func stepOf(
	title string,
	status domainRuntime.StepStatus,
) domainRuntime.StepProgress {
	return domainRuntime.StepProgress{Status: status, Step: domainStep.NewRunStep(title, "run.sh", false, "", true)}
}

func TestArrowRuntimeDTO_SideRun_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/runtime_side_run.json", dto.ArrowRuntimeDTOFrom(domainRuntime.ArrowRuntime{
		Ref: "github.com/acme/game@stable", State: domain.ArrowStateRunning,
		Execution: runOf(domain.MethodExecute, 4821, "Starting the server"),
		SideRun:   runOf("backup", 4907, "Saving the world"),
	}))
}

func TestArrowRuntimeDTO_LastSideReturn_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/runtime_last_side_return.json", dto.ArrowRuntimeDTOFrom(domainRuntime.ArrowRuntime{
		Ref: "github.com/acme/game@stable", State: domain.ArrowStateRunning,
		Execution: runOf(domain.MethodExecute, 4821, "Starting the server"),
		LastSideReturn: &domainRuntime.Return{
			ExecutionID: "b7206fd4-1c8e-4a35-93d9-e8f5a04c7b12", Method: "backup", Outcome: domainRuntime.ExecutionOutcomeSuccess,
			Steps: []domainRuntime.StepProgress{stepOf("Saving the world", domainRuntime.StepStatusCompleted)},
		},
	}))
}
