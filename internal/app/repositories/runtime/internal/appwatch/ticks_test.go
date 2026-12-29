package appwatch

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestEvery_Interval_Ticks(
	t *testing.T,
) {
	ticks, stop := Every(time.Millisecond)()
	defer stop()

	assert.False(t, (<-ticks).IsZero())
	assert.Nil(t, Every(0))
}
