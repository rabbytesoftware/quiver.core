package progress

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

func Send[T any](
	ctx context.Context,
	out chan<- flow.Event[T],
	event flow.Event[T],
) bool {
	select {
	case out <- event:
		return true
	case <-ctx.Done():
		return false
	}
}
