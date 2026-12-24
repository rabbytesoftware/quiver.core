package download_test

import (
	"testing"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

func activeQueue() download.QueueDTO {
	return download.QueueDTO{
		Paused: false,
		Jobs: []download.JobDTO{
			{
				ID: "0d6b8a54-3f1e-4c7d-9b60-2ae5d7f4c913", Namespace: "github.com/char2cs/crowbar@stable",
				Verb: "update", TargetRef: "v1.5.0", Stage: "downloading", Position: new(0), Files: 3,
				Received: 41943040, Total: new(int64(176160768)),
				QueuedAt: time.Date(2026, 12, 23, 14, 2, 11, 0, time.UTC),
			},
			{
				ID: "77af2c19-e05b-4d86-8f3a-61b9c4d20e7f", Namespace: "github.com/acme/blender@stable",
				Verb: "install", TargetRef: "v5.1.0", Stage: "queued", Position: new(1), Files: 1,
				Received: 0, Total: nil,
				QueuedAt: time.Date(2026, 12, 23, 14, 2, 40, 0, time.UTC),
			},
		},
	}
}

func TestQueueDTO_Read_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/download_list.json", activeQueue())
}
