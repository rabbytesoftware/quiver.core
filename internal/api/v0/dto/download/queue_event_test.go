package download_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

func TestQueueEventDTO_LiveMessage_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/download_queue.json", download.QueueEventDTO{
		Event:    "queue",
		QueueDTO: activeQueue(),
	})
}

func TestQueueEventDTO_EmptyQueue_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "../testdata/contract/download_queue_empty.json", download.QueueEventDTO{
		Event:    "queue",
		QueueDTO: download.QueueDTO{Paused: false, Jobs: []download.JobDTO{}},
	})
}
