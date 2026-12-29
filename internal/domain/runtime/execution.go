package runtime

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

// Execution is the run the arrow is currently performing. ID identifies that
// run: a stop or an update may take over an arrow while an earlier run is still
// alive, and progress reported by the run that was taken over must not land on
// the one that replaced it.
type Execution struct {
	ID        string            `json:"id"`
	Method    string            `json:"method"`
	Steps     []StepProgress    `json:"steps"`
	Variables map[string]string `json:"variables"`
	WorkDir   string            `json:"workDir,omitempty"`
	Surface   *Surface          `json:"surface,omitempty"`
	Stops     *Execution        `json:"stops,omitempty"`
	IsOver    bool              `json:"isOver,omitempty"`
	Family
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

func (e Execution) StepAtWork() int {
	return max(0, slices.IndexFunc(e.Steps, func(
		progress StepProgress,
	) bool {
		return progress.Status == StepStatusRunning
	}))
}

func (e Execution) RanThrough() bool {
	return len(e.Steps) > 0 && !slices.ContainsFunc(e.Steps, func(
		progress StepProgress,
	) bool {
		return !progress.LetsTheRunGoOn()
	})
}
