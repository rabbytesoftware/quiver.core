package runtime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRun_IsTheOneThatRunsOrTheOneItStops(
	t *testing.T,
) {
	run := &runtime.Execution{ID: "run"}
	stop := &runtime.Execution{ID: "stop", Stops: run}
	stopping := runtime.ArrowRuntime{Execution: stop}

	assert.Same(t, stop, stopping.Run("stop"))
	assert.Same(t, run, stopping.Run("run"))
	assert.Nil(t, stopping.Run("another"))
	assert.Nil(t, runtime.ArrowRuntime{Execution: run}.Run("another"))
	assert.Nil(t, runtime.ArrowRuntime{}.Run("run"))
}
