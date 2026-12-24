package runtimeinternal_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func savedWithoutABirth(
	state domain.ArrowState,
	method string,
	steps []domainRuntime.StepProgress,
) domainRuntime.ArrowRuntime {
	row := rowOf(state, method, arrowPID, steps)
	row.Execution.Birth = ""
	row.Execution.WorkDir = "/arrow"
	return row
}

func startedSteps() []domainRuntime.StepProgress {
	steps := plainSteps()
	steps[0].Status = domainRuntime.StepStatusRunning
	return steps
}

func pendingSteps() []domainRuntime.StepProgress {
	steps := plainSteps()
	steps[0].Status = domainRuntime.StepStatusPending
	return steps
}

func TestRecover_SavedWithoutABirth_IsTakenBackOnlyWhenItIsRecognised(
	t *testing.T,
) {
	wasDetached := savedWithoutABirth(domain.ArrowStateStopping, domain.MethodStop, pendingSteps())
	unknown := &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: arrowPID}}}
	known := started(arrowPID)
	withWindow := known
	withWindow.HasInterface = true
	wasDetached.Process = unknown
	tests := map[string]struct {
		row     domainRuntime.ArrowRuntime
		knows   bool
		isGone  bool
		state   domain.ArrowState
		process *domainRuntime.Process
		ended   []int
	}{
		"running, recognised": {
			row: savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()), knows: true,
			state: domain.ArrowStateRunning, process: &known,
		},
		"running, recognised, with an interface": {
			row: savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, windowSteps()), knows: true,
			state: domain.ArrowStateReady, ended: []int{arrowPID},
		},
		"running, a stranger": {
			row:   savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()),
			state: domain.ArrowStateDetached, process: unknown,
		},
		"running, gone": {
			row: savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()), isGone: true,
			state: domain.ArrowStateReady,
		},
		"stopping, recognised": {
			row: savedWithoutABirth(domain.ArrowStateStopping, domain.MethodStop, pendingSteps()), knows: true,
			state: domain.ArrowStateRunning, process: &known,
		},
		"stopping, the number may be a stop step's own": {
			row: savedWithoutABirth(domain.ArrowStateStopping, domain.MethodStop, startedSteps()), knows: true,
			state: domain.ArrowStateDetached, process: unknown,
		},
		"stopping, it was detached before": {
			row: wasDetached, knows: true,
			state: domain.ArrowStateDetached, process: unknown,
		},
		"stopping, gone": {
			row: savedWithoutABirth(domain.ArrowStateStopping, domain.MethodStop, pendingSteps()), isGone: true,
			state: domain.ArrowStateReady,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &machine{alive: map[int]bool{arrowPID: !tc.isGone}, knows: tc.knows}

			_, got := recoverRow(t, m, tc.row)

			assert.Equal(t, tc.state, got.State)
			assert.Equal(t, tc.process, got.Process)
			assert.Equal(t, tc.ended, m.ended)
			assert.Equal(t, tc.state == domain.ArrowStateRunning, m.runs[arrowPID] != nil)
		})
	}
}

func TestRecover_SavedWithoutABirth_AsksWithWhatTheRowSays(
	t *testing.T,
) {
	before := time.Now()
	m := &machine{alive: map[int]bool{arrowPID: true}}

	recoverRow(t, m, savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()))

	assert.Equal(t, arrowPID, m.request.PID)
	assert.Equal(t, "/arrow", m.request.WorkDir)
	assert.WithinRange(t, m.request.Before, before.Add(-time.Second), time.Now())
}
