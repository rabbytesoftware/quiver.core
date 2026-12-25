package progress

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

func TestSend_UntilTheContextEnds(
	t *testing.T,
) {
	event := flow.Event[int]{Kind: flow.EventStep, Name: "Unpack"}
	listened := make(chan flow.Event[int], 1)
	ended, end := context.WithCancel(t.Context())
	end()

	assert.True(t, Send(t.Context(), listened, event))
	assert.Equal(t, event, <-listened)
	assert.False(t, Send(ended, make(chan flow.Event[int]), event))
}
