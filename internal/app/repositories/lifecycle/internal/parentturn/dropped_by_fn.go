package parentturn

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type DroppedByFn func(
	ctx context.Context,
	job downloadjob.Job,
) ([]domain.Namespace, error)
