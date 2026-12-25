package runtime

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewTicker_Interval_Ticks(
	t *testing.T,
) {
	ticks, stop := NewTicker(time.Millisecond)
	defer stop()

	assert.False(t, (<-ticks).IsZero())
}
