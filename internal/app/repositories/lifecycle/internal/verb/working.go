package verb

import "context"

type Working interface {
	RecoverJobs(
		ctx context.Context,
	)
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
