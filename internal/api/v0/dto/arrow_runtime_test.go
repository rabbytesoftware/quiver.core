package dto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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

func TestArrowRuntimeDTO_SideRun_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/runtime_side_run.json", dto.ArrowRuntimeDTO{
		Namespace: "github.com/acme/game@stable", State: "running",
		ActiveRun: &dto.RunRecordDTO{
			Method: "_execute", PID: 4821,
			Steps: []dto.StepProgressDTO{{Index: 0, Status: "running", Title: "Starting the server", Type: "run"}},
		},
		SideRun: &dto.RunRecordDTO{
			Method: "backup", PID: 4907,
			Steps: []dto.StepProgressDTO{{Index: 0, Status: "running", Title: "Saving the world", Type: "run"}},
		},
	})
}

func TestArrowRuntimeDTO_LastSideReturn_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/runtime_last_side_return.json", dto.ArrowRuntimeDTO{
		Namespace: "github.com/acme/game@stable", State: "running",
		ActiveRun: &dto.RunRecordDTO{
			Method: "_execute", PID: 4821,
			Steps: []dto.StepProgressDTO{{Index: 0, Status: "running", Title: "Starting the server", Type: "run"}},
		},
		LastSideReturn: &dto.ReturnDTO{
			ExecutionID: "b7206fd4-1c8e-4a35-93d9-e8f5a04c7b12", Method: "backup", Outcome: "success",
			Steps: []dto.StepProgressDTO{{Index: 0, Status: "completed", Title: "Saving the world", Type: "run"}},
		},
	})
}
