package jobrunner

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

type Holding interface {
	Sweep(
		queue downloadjob.Queue,
	) error
}
