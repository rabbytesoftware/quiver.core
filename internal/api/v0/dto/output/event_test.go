package output_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

func TestEventDTO_Text_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/output_text.json", output.TextEventFrom(models.OutputFeed{
		Method: "_execute", ExecutionID: "9c1e4b7a-d206-4f58-8e3d-75a1f0c62b94",
	}, "Listening on 8080\n"))
}

func TestEventDTO_Ended_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/output_ended.json", output.EndedEventFrom(models.OutputFeed{
		Method: "_execute", ExecutionID: "9c1e4b7a-d206-4f58-8e3d-75a1f0c62b94",
	}))
}
