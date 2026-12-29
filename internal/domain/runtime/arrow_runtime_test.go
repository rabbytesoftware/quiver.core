package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestArrowRuntime_StateAtRest_AnAppOpenedByHandDoesntCount(
	t *testing.T,
) {
	opened := Execution{Method: domain.MethodExecute, PID: 7}
	withSteps, beside, method, unknown := opened, opened, opened, opened
	withSteps.Steps = []StepProgress{{}}
	beside.Beside = &Execution{}
	method.Method = "reload"
	unknown.PID = 0
	running := func(run *Execution) *ArrowRuntime {
		return &ArrowRuntime{State: domain.ArrowStateRunning, Execution: run}
	}
	testCases := []struct {
		name string
		row  *ArrowRuntime
		want domain.ArrowState
	}{
		{name: "no row", want: domain.ArrowStateAbsent},
		{name: "opened by hand", row: running(&opened), want: domain.ArrowStateReady},
		{name: "opened by hand and stopping", row: &ArrowRuntime{State: domain.ArrowStateStopping, Execution: &opened}, want: domain.ArrowStateStopping},
		{name: "a run of Core", row: running(&withSteps), want: domain.ArrowStateRunning},
		{name: "with a method beside it", row: running(&beside), want: domain.ArrowStateRunning},
		{name: "another method", row: running(&method), want: domain.ArrowStateRunning},
		{name: "no program", row: running(&unknown), want: domain.ArrowStateRunning},
		{name: "no run", row: running(nil), want: domain.ArrowStateRunning},
		{name: "outdated", row: &ArrowRuntime{State: domain.ArrowStateOutdated}, want: domain.ArrowStateOutdated},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.row.StateAtRest())
		})
	}
}
