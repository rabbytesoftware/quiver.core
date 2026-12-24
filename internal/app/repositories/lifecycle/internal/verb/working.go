package verb

import (
	"context"
)

type Working interface {
	StartJobs(
		ctx context.Context,
	)
	GoOnWithJobs(
		ctx context.Context,
	)
	StopJobs(
		ctx context.Context,
	) error
}
