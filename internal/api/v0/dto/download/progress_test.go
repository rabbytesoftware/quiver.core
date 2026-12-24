package download_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestProgressDTO_KnownSize_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/download_progress.json", download.ProgressDTO{
		Event: "progress", JobID: "0d6b8a54-3f1e-4c7d-9b60-2ae5d7f4c913",
		Received: 47185920, Total: new(int64(176160768)), Rate: 3355443, ETASeconds: new(int64(39)),
	})
}

func TestProgressDTO_UnknownSize_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/download_progress_unknown_size.json", download.ProgressDTO{
		Event: "progress", JobID: "77af2c19-e05b-4d86-8f3a-61b9c4d20e7f",
		Received: 1048576, Total: nil, Rate: 524288, ETASeconds: nil,
	})
}

func TestProgressDTOFrom_NamesTheJob(
	t *testing.T,
) {
	total, eta := int64(100), int64(6)

	got := download.ProgressDTOFrom("a", downloadjob.Progress{
		Files: 2, Received: 40, Total: &total, Rate: 10, ETASeconds: &eta,
	})

	assert.Equal(t, download.ProgressDTO{
		Event: "progress", JobID: "a", Received: 40, Total: &total, Rate: 10, ETASeconds: &eta,
	}, got)
}
