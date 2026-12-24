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
	JobID     string            `json:"jobId,omitempty"`
	Holding   string            `json:"holding,omitempty"`
	Ports     []string          `json:"ports,omitempty"`
	Service   bool              `json:"service,omitempty"`
	Stops     *Execution        `json:"stops,omitempty"`
	IsOver    bool              `json:"isOver,omitempty"`
	Family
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
