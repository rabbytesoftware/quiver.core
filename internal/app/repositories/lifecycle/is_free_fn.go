package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type IsFreeFn func(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error)
