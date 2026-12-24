package downloadqueue

import "context"

type Recording interface {
	RecordSteps(
		ctx context.Context,
		id string,
	) error
	RecordFailure(
		ctx context.Context,
		id string,
		reason error,
	) error
}
