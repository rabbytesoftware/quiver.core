package runtime

import "github.com/rabbytesoftware/quiver.core/internal/domain"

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
	PID       int               `json:"pid,omitempty"`
	StartedAt string            `json:"startedAt,omitempty"`
	WorkDir   string            `json:"workDir,omitempty"`
	Surface   *Surface          `json:"surface,omitempty"`
	Stopping  *Execution        `json:"stopping,omitempty"`
	Beside    *Execution        `json:"beside,omitempty"`
}

func (e *Execution) WasOpenedByHand() bool {
	return e != nil && e.Method == domain.MethodExecute && e.PID > 0 && len(e.Steps) == 0 && e.Beside == nil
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
