package runtime

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

type show func(
	name string,
	state component.StepState,
)

func showOn[T any](
	ctx context.Context,
	out chan<- flow.Event[T],
) show {
	return func(name string, state component.StepState) {
		send(ctx, out, flow.Event[T]{Kind: flow.EventStep, Name: name, State: state})
	}
}
