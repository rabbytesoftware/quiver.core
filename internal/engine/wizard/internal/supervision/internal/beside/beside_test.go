package beside_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/supervision/internal/beside"
)

func TestRuns_Close_CancelsWhatRunsAndWaitsForIt(
	t *testing.T,
) {
	runs := beside.New()
	runs.Open("arrow")
	begun, hasEnded := make(chan struct{}), false
	answered := make(chan bool, 1)
	go func() {
		answered <- runs.Run(context.Background(), "arrow", func(
			ctx context.Context,
		) {
			close(begun)
			<-ctx.Done()
			hasEnded = true
		})
	}()
	<-begun

	runs.Close("arrow")

	assert.True(t, hasEnded)
	assert.True(t, <-answered)
}

func TestRuns_Run_WithoutAnArrowThatRuns_IsRefused(
	t *testing.T,
) {
	runs := beside.New()
	runs.Open("over")
	runs.Close("over")
	runs.Close("over")

	for _, id := range []string{"over", "never"} {
		assert.False(t, runs.Run(context.Background(), id, func(context.Context) { t.Error("it ran") }))
	}
}
