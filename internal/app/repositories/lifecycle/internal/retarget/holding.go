package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Holding interface {
	Hold(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Retired(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domain.Namespace, error)
	Refresh(
		ctx context.Context,
		job downloadjob.Job,
	) error
}
