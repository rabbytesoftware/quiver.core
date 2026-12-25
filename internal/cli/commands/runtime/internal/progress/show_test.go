package progress

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

func recording(
	shown *[]component.Step,
) Show {
	return func(name string, state component.StepState) {
		*shown = append(*shown, component.Step{Name: name, State: state})
	}
}

func TestShowOn_SendsTheStep(
	t *testing.T,
) {
	out := make(chan flow.Event[output.Watch], 1)

	ShowOn(t.Context(), out)("Unpack", component.StepRunning)

	assert.Equal(t, flow.Event[output.Watch]{Kind: flow.EventStep, Name: "Unpack", State: component.StepRunning}, <-out)
}
