package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRun_IsTheOneThatRunsOrTheOneItStops(
	t *testing.T,
) {
	run := &Execution{ID: "run"}
	stop := &Execution{ID: "stop", Stops: run}
	stopping := ArrowRuntime{Execution: stop}

	assert.Same(t, stop, stopping.Run("stop"))
	assert.Same(t, run, stopping.Run("run"))
	assert.Nil(t, stopping.Run("another"))
	assert.Nil(t, ArrowRuntime{Execution: run}.Run("another"))
	assert.Nil(t, ArrowRuntime{}.Run("run"))
}
