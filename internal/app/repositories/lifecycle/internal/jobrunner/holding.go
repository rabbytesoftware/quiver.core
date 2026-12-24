package jobrunner

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

type Holding interface {
	Claim(
		job downloadjob.Job,
	) error
	Sweep(
		queue downloadjob.Queue,
	) error
}
