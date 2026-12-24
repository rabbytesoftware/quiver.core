package transcript

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFeed_Ended_GivesTheLastPartThenWhy(
	t *testing.T,
) {
	tests := map[string]error{
		"the run is over": nil,
		"it was cut off":  ErrStopped,
	}
	for name, why := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			f := &feed{parts: make(chan string, 1)}
			f.parts <- "last"

			f.end(why)

			assert.Equal(t, "last", <-f.Parts())
			_, more := <-f.Parts()
			assert.False(t, more)
			assert.Equal(t, why, f.Err())
		})
	}
}
