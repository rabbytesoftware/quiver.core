package runtime

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type ExecutionOutcome string

const (
	ExecutionOutcomeSuccess   ExecutionOutcome = "success"
	ExecutionOutcomeFailed    ExecutionOutcome = "failed"
	ExecutionOutcomeCancelled ExecutionOutcome = "cancelled"
	ExecutionOutcomeUnknown   ExecutionOutcome = "unknown"
)

type Execution struct {
	ID        string            `json:"id"`
	Method    string            `json:"method"`
	Steps     []StepProgress    `json:"steps"`
	Variables map[string]string `json:"variables"`
	WorkDir   string            `json:"workDir,omitempty"`
	Surface   *Surface          `json:"surface,omitempty"`
	Ports     []string          `json:"ports,omitempty"`
	Service   bool              `json:"service,omitempty"`
	Stops     *Execution        `json:"stops,omitempty"`
	IsOver    bool              `json:"isOver,omitempty"`
	Group     int               `json:"group,omitempty"`
	ProcessID
}

func (e Execution) PlannedSteps() []step.Step {
	steps := make([]step.Step, len(e.Steps))
	for i, progress := range e.Steps {
		steps[i] = progress.Step
	}
	return steps
}

func (e Execution) HasInterface() bool {
	return slices.ContainsFunc(e.Steps, func(
		progress StepProgress,
	) bool {
		return step.OpensSurface(progress.Step)
	})
}

// Return is how a run ended. ExecutionID is the ID of the Execution it
// ended, empty for a return recorded before returns carried one.
type Return struct {
	ExecutionID string            `json:"executionId,omitempty"`
	Method      string            `json:"method"`
	Outcome     ExecutionOutcome  `json:"outcome"`
	Steps       []StepProgress    `json:"steps"`
	Variables   map[string]string `json:"variables"`
}
