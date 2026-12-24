package runtime

import "context"

func receive[T any](
	ctx context.Context,
	from <-chan T,
) (value T, open bool) {
	select {
	case value, open = <-from:
		return value, open
	case <-ctx.Done():
		return value, false
	}
}
