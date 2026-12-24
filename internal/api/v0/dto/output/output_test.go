package output_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

func TestDTO_Data_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/output.json", output.DTOFrom(models.Output{
		Method: "_install", ExecutionID: "41aa6d0e-58c3-4b92-a7f1-0c9e2d84b635",
		Text: "Unpacking files\nDone\n", Truncated: true, Running: false,
	}))
}
