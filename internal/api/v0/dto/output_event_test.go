package dto_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

func TestOutputEventDTO_Text_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/output_text.json", dto.OutputEventDTO{
		Event: dto.OutputEventText, Method: "execute", ExecutionID: "9c1e4b7a-d206-4f58-8e3d-75a1f0c62b94",
		Text: new("Listening on 8080\n"),
	})
}

func TestOutputEventDTO_Ended_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/output_ended.json", dto.OutputEventDTO{
		Event: dto.OutputEventEnded, Method: "execute", ExecutionID: "9c1e4b7a-d206-4f58-8e3d-75a1f0c62b94",
	})
}
