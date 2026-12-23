package dto_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

func TestDownloadProgressDTO_KnownSize_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/download_progress.json", dto.DownloadProgressDTO{
		Event: dto.DownloadProgressEvent, JobID: "0d6b8a54-3f1e-4c7d-9b60-2ae5d7f4c913",
		Received: 47185920, Total: new(int64(176160768)), Rate: 3355443, ETASeconds: new(int64(39)),
	})
}

func TestDownloadProgressDTO_UnknownSize_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "testdata/contract/download_progress_unknown_size.json", dto.DownloadProgressDTO{
		Event: dto.DownloadProgressEvent, JobID: "77af2c19-e05b-4d86-8f3a-61b9c4d20e7f",
		Received: 1048576, Total: nil, Rate: 524288, ETASeconds: nil,
	})
}
