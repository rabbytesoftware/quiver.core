package jobrunner

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCrew_WakesOnceForSeveralCalls(
	t *testing.T,
) {
	crew := newCrew()

	crew.wake()
	crew.wake()

	<-crew.signal
	assert.Empty(t, crew.signal)
}

func TestCrew_WorkThatEndsWakes_AndNoneStartsAfterTheStop(
	t *testing.T,
) {
	crew := newCrew()
	worked := make(chan struct{}, 1)

	assert.True(t, crew.spawn(t.Context(), func() { worked <- struct{}{} }))
	<-worked
	<-crew.signal
	require.NoError(t, crew.running.Stop(t.Context()))

	assert.False(t, crew.spawn(t.Context(), func() { t.Error("started after the stop") }))
}
