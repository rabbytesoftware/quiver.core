package runtime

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

	value, open := receive(t.Context(), values)
	assert.Equal(t, 7, value)
	assert.True(t, open)

	value, open = receive(ended, values)
	assert.Zero(t, value)
	assert.False(t, open)

	close(values)
	value, open = receive(t.Context(), values)
	assert.Zero(t, value)
	assert.False(t, open)
}
