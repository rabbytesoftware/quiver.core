package progress

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

type Show func(
	name string,
	state component.StepState,
)

func ShowOn[T any](
	ctx context.Context,
	out chan<- flow.Event[T],
) Show {
	return func(name string, state component.StepState) {
		Send(ctx, out, flow.Event[T]{Kind: flow.EventStep, Name: name, State: state})
	}
}
