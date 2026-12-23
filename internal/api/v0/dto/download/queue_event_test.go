package download_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

func TestQueueEventDTO_LiveMessage_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "../testdata/contract/download_queue.json", download.QueueEventDTO{
		Event:    download.QueueEvent,
		QueueDTO: activeQueue(),
	})
}

func TestQueueEventDTO_EmptyQueue_MatchesContract(t *testing.T) {
	contractexample.ContractExample(t, "../testdata/contract/download_queue_empty.json", download.QueueEventDTO{
		Event:    download.QueueEvent,
		QueueDTO: download.QueueDTO{Paused: false, Jobs: []download.JobDTO{}},
	})
}
