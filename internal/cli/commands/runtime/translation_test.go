package runtime

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/flow"
)

func TestTranslation_MethodBesideTheArrow_ShowsItsOwnSteps(
	t *testing.T,
) {
	step := apidto.StepProgressDTO{Status: "running", Title: "Saving the world"}
	failed := apidto.StepProgressDTO{Status: "failed", Title: "Saving the world"}
	arrow := &apidto.RunRecordDTO{Method: "_execute", Steps: []apidto.StepProgressDTO{{Status: "running", Title: "Serving"}}}
	beside := apidto.ArrowRuntimeDTO{
		State: "running", ActiveRun: arrow,
		SideRun: &apidto.RunRecordDTO{Method: "backup", Steps: []apidto.StepProgressDTO{step}},
	}
	events := make(chan apidto.ArrowRuntimeDTO, 4)
	events <- apidto.ArrowRuntimeDTO{State: "running", ActiveRun: arrow}
	events <- beside
	events <- beside
	events <- apidto.ArrowRuntimeDTO{State: "running", ActiveRun: arrow, LastSideReturn: &apidto.ReturnDTO{
		ExecutionID: "side-1", Method: "backup", Outcome: "failed", Steps: []apidto.StepProgressDTO{failed},
	}}

	var got []flow.Event[output.Run]
	for event := range translateRun(t.Context(), events, "github.com/user/app", "backup", apidto.ArrowRuntimeDTO{}) {
		got = append(got, event)
	}

	assert.Len(t, got, 2)
	assert.Equal(t, flow.Event[output.Run]{
		Kind: flow.EventStep, Name: "Saving the world", State: component.StepRunning,
	}, got[0])
	assert.Equal(t, flow.EventFailed, got[1].Kind)
	assert.EqualError(t, got[1].Err, `backup github.com/user/app: failed at step 1/1 "Saving the world" (state running)`)
}

func TestTranslation_NobodyListens_StopsShowingSteps(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	tr := &translation{out: make(chan flow.Event[output.Run]), op: "backup", seen: map[int]string{}}

	tr.steps(ctx, apidto.ArrowRuntimeDTO{SideRun: &apidto.RunRecordDTO{
		Method: "backup", Steps: []apidto.StepProgressDTO{{Status: "running"}},
	}})

	assert.Equal(t, map[int]string{0: "running"}, tr.seen)
}
