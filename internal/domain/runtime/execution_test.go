package runtime

import (
	"encoding/json"
	"testing"
	"time"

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
	started := time.Date(2026, time.December, 23, 21, 0, 0, 7000, time.UTC)
	want := ArrowRuntime{
		Ref:            "github.com/acme/tool@v1",
		Execution:      &Execution{ID: "one", PID: 71, StartedAt: started},
		SideRun:        &Execution{ID: "two", Method: "backup", PID: 72, StartedAt: started},
		LastSideReturn: &Return{ExecutionID: "zero", Method: "backup", Outcome: ExecutionOutcomeCancelled},
		Process:        &Process{PID: 71, StartedAt: started, HasInterface: true},
	}

	raw, err := json.Marshal(want)
	require.NoError(t, err)
	var got ArrowRuntime
	require.NoError(t, json.Unmarshal(raw, &got))

	assert.Equal(t, want, got)
}

func TestArrowRuntime_SavedBeforeStartTimes_StillLoads(
	t *testing.T,
) {
	var got ArrowRuntime
	require.NoError(t, json.Unmarshal([]byte(`{"Ref":"a","State":"running","Execution":{"id":"one","method":"_execute","steps":null,"variables":null,"pid":71},"LastReturn":null,"PendingDepSync":null}`), &got))

	assert.Equal(t, ArrowRuntime{
		Ref:       "a",
		State:     "running",
		Execution: &Execution{ID: "one", Method: "_execute", PID: 71},
	}, got)
}
