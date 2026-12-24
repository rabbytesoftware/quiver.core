package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestEndExecution_EmitEvent_RecordsHowTheRunEnded(
	t *testing.T,
) {
	run := domainRuntime.Execution{
		ID:           "stop",
		Method:       domain.MethodStop,
		Steps:        []domainRuntime.StepProgress{},
		StepsSkipped: true,
		Variables:    map[string]string{"PORT": "7777"},
	}

	got := runtimecmds.EndExecution{
		Namespace:   testNs(),
		ExecutionID: "stop",
		Outcome:     domainRuntime.ExecutionOutcomeSuccess,
	}.EmitEvent(&domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateStopping, Execution: &run})

	assert.Equal(t, domainRuntime.ArrowRuntime{
		Ref:   testNs(),
		State: domain.ArrowStateReady,
		LastReturn: &domainRuntime.Return{
			ExecutionID:  "stop",
			Method:       domain.MethodStop,
			Outcome:      domainRuntime.ExecutionOutcomeSuccess,
			Steps:        []domainRuntime.StepProgress{},
			StepsSkipped: true,
			Variables:    map[string]string{"PORT": "7777"},
		},
	}, got)
}
