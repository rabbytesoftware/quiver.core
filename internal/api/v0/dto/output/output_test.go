package output_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
)

func TestOutputDTO_Data_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "../testdata/contract/output.json", output.OutputDTO{
		Method: "install", ExecutionID: "41aa6d0e-58c3-4b92-a7f1-0c9e2d84b635",
		Text: "Unpacking files\nDone\n", Truncated: true, Running: false,
	})
}
