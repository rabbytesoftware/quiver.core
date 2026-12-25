package jobrunner

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Holding interface {
	Claim(
		job downloadjob.Job,
	) error
	Sweep(
		queueOf func() (downloadjob.Queue, error),
	) error
	Unrestored() []domain.Namespace
}
