package output_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/tests/contractexample"
)

var printed = domainRuntime.Output{Text: "Listening on 8080\n", Next: 18, Running: true}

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
