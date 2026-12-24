package steering

import "context"

type Steering interface {
	GoOn(
		ctx context.Context,
	)
	Cancel(
		jobID string,
	) (isCancelled bool)
}
