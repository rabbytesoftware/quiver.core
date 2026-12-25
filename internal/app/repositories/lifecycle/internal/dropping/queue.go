package dropping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Queue interface {
	Queue(
		ctx context.Context,
	) (downloadjob.Queue, error)
}
