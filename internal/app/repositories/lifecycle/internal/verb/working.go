package verb

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Working interface {
	StartJobs(
		ctx context.Context,
		adopted domain.Namespace,
	)
	GoOnWithJobs(
		ctx context.Context,
	)
	StopJobs(
		ctx context.Context,
	) error
}
