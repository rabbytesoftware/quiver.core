package verb

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Working interface {
	StartJobs(
		ctx context.Context,
		adopted domain.Namespace,
		commit string,
	)
	Answered()
	GoOnWithJobs(
		ctx context.Context,
	)
	StopJobs(
		ctx context.Context,
	) error
}
