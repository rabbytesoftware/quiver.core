package download_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

func TestAcceptedJobDTO_Data_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/accepted_job.json", download.AcceptedJobDTO{JobID: "0d6b8a54-3f1e-4c7d-9b60-2ae5d7f4c913"})
}
