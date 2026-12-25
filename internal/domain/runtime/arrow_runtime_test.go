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

func TestRuns_AreTheMainOneTheOneBesideAndTheOneBeingStopped(
	t *testing.T,
) {
	run, beside := Execution{ID: "run"}, Execution{ID: "beside"}
	stop := Execution{ID: "stop", Stops: &run}

	assert.Empty(t, ArrowRuntime{}.Runs())
	assert.Equal(t, []Execution{beside}, ArrowRuntime{SideRun: &beside}.Runs())
	assert.Equal(t, []Execution{stop, beside, run}, ArrowRuntime{Execution: &stop, SideRun: &beside}.Runs())
}

func TestPorts_AreThoseOfEveryRunOnce(
	t *testing.T,
) {
	run, beside := Execution{Ports: []string{"QUERY", "GAME"}}, Execution{Ports: []string{"BACKUP", "GAME"}}
	stop := Execution{Stops: &run}

	assert.Empty(t, ArrowRuntime{}.Ports())
	assert.Equal(t, []string{"BACKUP", "GAME", "QUERY"}, ArrowRuntime{Execution: &stop, SideRun: &beside}.Ports())
}
