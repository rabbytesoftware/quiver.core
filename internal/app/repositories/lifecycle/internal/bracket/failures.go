package bracket

import "context"

type Failures interface {
	RecordFailure(
		ctx context.Context,
		jobID string,
		reason error,
	) error
}
