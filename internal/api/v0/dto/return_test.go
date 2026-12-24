package dto_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestReturnDTO_JSON_EmptyStepsSerializeAsArray(t *testing.T) {
	raw, err := json.Marshal(dto.ReturnDTOFrom(&domainRuntime.Return{Method: domain.MethodUninstall}))
	require.NoError(t, err)

	assert.Contains(t, string(raw), `"steps":[]`)
}

func TestReturnDTO_UnknownOutcome_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/return_unknown.json", dto.ReturnDTO{
		ExecutionID: "9c1e4b7a-d206-4f58-8e3d-75a1f0c62b94", Method: "_execute", Outcome: "unknown",
		Steps: []dto.StepProgressDTO{{Index: 0, Status: "running", Title: "Starting the server", Type: "run"}},
	})
}

func TestReturnDTO_FailedStep_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/return_failed_step.json", dto.ReturnDTO{
		ExecutionID: "41aa6d0e-58c3-4b92-a7f1-0c9e2d84b635", Method: "_install", Outcome: "failed",
		Steps: []dto.StepProgressDTO{
			{Index: 0, Status: "completed", Title: "Downloading", Type: "fetch"},
			{
				Index: 1, Status: "failed", Title: "Unpacking", Type: "run", Error: new("exit status 1"),
				Output: "Unpacking files\nNo space left on device\n",
			},
		},
	})
}

func TestStepsSkipped_IsPassedOn(
	t *testing.T,
) {
	run := dto.RunRecordDTOFrom(&domainRuntime.Execution{Method: domain.MethodStop, StepsSkipped: true})
	ended := dto.ReturnDTOFrom(&domainRuntime.Return{Method: domain.MethodStop, StepsSkipped: true})

	assert.Equal(t, &dto.RunRecordDTO{Method: "_stop", Steps: []dto.StepProgressDTO{}, StepsSkipped: true}, run)
	assert.Equal(t, &dto.ReturnDTO{Method: "_stop", Steps: []dto.StepProgressDTO{}, StepsSkipped: true}, ended)
}
