package progress

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReceive_AValueAClosedChannelOrTheEndOfTheContext(
	t *testing.T,
) {
	values := make(chan int, 1)
	values <- 7
	ended, end := context.WithCancel(t.Context())
	end()

	value, open := Receive(t.Context(), values)
	assert.Equal(t, 7, value)
	assert.True(t, open)

	value, open = Receive(ended, values)
	assert.Zero(t, value)
	assert.False(t, open)

	close(values)
	value, open = Receive(t.Context(), values)
	assert.Zero(t, value)
	assert.False(t, open)
}
