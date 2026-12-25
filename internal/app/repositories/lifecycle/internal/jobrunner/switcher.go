package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Switcher interface {
	Hold(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Retired(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domain.Namespace, error)
}
