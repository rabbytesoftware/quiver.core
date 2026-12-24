package bound

import "context"

type Eraser interface {
	Erase(
		ctx context.Context,
		aggregateID string,
	) error
}
