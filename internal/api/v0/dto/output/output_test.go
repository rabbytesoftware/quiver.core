package output_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/tests/contractexample"
)

var printed = domainRuntime.Output{ExecutionID: "3f0c9a52-7d1e-4b86-9c1f-5a2be08d6e47", Text: "Listening on 8080\n", Next: 18, Running: true}

func TestDTOFrom_Data_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/output.json", output.DTOFrom("execute", printed))
}

func TestEventDTOFrom_Data_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/output_event.json", output.EventDTOFrom(printed))
}

func TestEventDTO_Ended_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/output_ended.json", output.EventDTO{Event: output.EventEnded})
}

func TestDTOFrom_ATextFromBeforeTheIDs_LeavesItOut(
	t *testing.T,
) {
	encoded, err := json.Marshal(output.DTOFrom("execute", domainRuntime.Output{Text: "old\n", Next: 4}))

	require.NoError(t, err)
	assert.JSONEq(t, `{"method":"execute","text":"old\n","next":4,"reset":false,"running":false}`, string(encoded))
}
