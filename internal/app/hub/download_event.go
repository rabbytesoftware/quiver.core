package hub

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

type DownloadEvent struct {
	Queue    downloadjob.Queue
	JobID    string
	Progress *downloadjob.Progress
}
