package runtime

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestExecution_HasInterface_WhenAnyStepOpensOne(
	t *testing.T,
) {
	run := step.NewRunStep("prepare", "./prepare", false, "", true)
	serve := step.NewRunStep("serve", "./serve", false, "", true).WithUI(step.UIOptions{Title: "Files"})

	assert.True(t, Execution{Steps: []StepProgress{{Step: run}, {Step: serve}}}.HasInterface())
	assert.False(t, Execution{Steps: []StepProgress{{Step: run}, {}}}.HasInterface())
	assert.False(t, Execution{}.HasInterface())
}

func TestArrowRuntime_RoundTrip_KeepsTheProcessAndTheRunBesideIt(
	t *testing.T,
) {
	process := ProcessID{PID: 71, Birth: "9f/250"}
	want := ArrowRuntime{
		Ref: "github.com/acme/tool@v1",
		Execution: &Execution{
			ID:     "stop",
			Stops:  &Execution{ID: "one", IsOver: true, Family: Family{ProcessID: process}},
			Family: Family{ProcessID: process},
		},
		SideRun:        &Execution{ID: "two", Method: "backup", Family: Family{ProcessID: ProcessID{PID: 72, Birth: "9f/300"}}},
		LastSideReturn: &Return{ExecutionID: "zero", Method: "backup", Outcome: ExecutionOutcomeCancelled},
		Process:        &Process{Family: Family{ProcessID: process, Group: 71}, HasInterface: true},
	}

	raw, err := json.Marshal(want)
	require.NoError(t, err)
	var got ArrowRuntime
	require.NoError(t, json.Unmarshal(raw, &got))

	assert.Equal(t, want, got)
}

func TestArrowRuntime_SavedByAnOlderVersion_StillLoads(
	t *testing.T,
) {
	var got ArrowRuntime
	require.NoError(t, json.Unmarshal([]byte(`{"Ref":"a","State":"running","Execution":{"id":"one","method":"_execute","steps":null,"variables":null,"pid":71},"LastReturn":null,"PendingDepSync":null}`), &got))

	assert.Equal(t, ArrowRuntime{
		Ref:       "a",
		State:     "running",
		Execution: &Execution{ID: "one", Method: "_execute", Family: Family{ProcessID: ProcessID{PID: 71}}},
	}, got)
}

func TestExecution_PlannedSteps_InTheirOrder(
	t *testing.T,
) {
	first := step.NewRunStep("prepare", "./prepare", false, "", true)
	second := step.NewRunStep("serve", "./serve", false, "", true)

	assert.Equal(t, []step.Step{first, second}, Execution{Steps: []StepProgress{{Step: first}, {Step: second}}}.PlannedSteps())
	assert.Empty(t, Execution{}.PlannedSteps())
}

func TestExecution_StepAtWork(
	t *testing.T,
) {
	done, atWork, waiting := StepProgress{Status: StepStatusCompleted}, StepProgress{Status: StepStatusRunning}, StepProgress{Status: StepStatusPending}
	tests := map[string]struct {
		steps []StepProgress
		want  int
	}{
		"the second one runs": {[]StepProgress{done, atWork, waiting}, 1},
		"none has begun":      {[]StepProgress{waiting, waiting}, 0},
		"there are none":      {nil, 0},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, Execution{Steps: tc.steps}.StepAtWork())
		})
	}
}

func TestExecution_RanThrough(
	t *testing.T,
) {
	fatal, harmless := step.NewRunStep("", "false", false, "", true), step.NewRunStep("", "false", false, "", false)
	tests := map[string]struct {
		steps []StepProgress
		want  bool
	}{
		"it never had a step":            {nil, false},
		"each step ended well":           {[]StepProgress{{Status: StepStatusCompleted}, {Status: StepStatusCompleted}}, true},
		"one failed that may":            {[]StepProgress{{Status: StepStatusFailed, Step: harmless}, {Status: StepStatusCompleted}}, true},
		"the last one failed":            {[]StepProgress{{Status: StepStatusCompleted}, {Status: StepStatusFailed, Step: fatal}}, false},
		"one failed and nobody knows it": {[]StepProgress{{Status: StepStatusFailed}}, false},
		"the last one still runs":        {[]StepProgress{{Status: StepStatusCompleted}, {Status: StepStatusRunning}}, false},
		"the last one never began":       {[]StepProgress{{Status: StepStatusCompleted}, {Status: StepStatusPending}}, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, Execution{Steps: tc.steps}.RanThrough())
		})
	}
}
