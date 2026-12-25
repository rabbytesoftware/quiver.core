package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type MovableQueue interface {
	Queue(
		ctx context.Context,
	) (downloadjob.Queue, error)
	Move(
		ctx context.Context,
		id string,
		position int,
	) error
}
