package commands

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const LocalQueue = "local"

func queueOf(
	current *downloadjob.Queue,
) downloadjob.Queue {
	if current == nil {
		return downloadjob.Queue{}
	}
	return downloadjob.Queue{Paused: current.Paused, Jobs: slices.Clone(current.Jobs)}
}
