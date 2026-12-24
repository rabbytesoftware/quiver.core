package runtime

type ExecutionOutcome string

const (
	ExecutionOutcomeSuccess   ExecutionOutcome = "success"
	ExecutionOutcomeFailed    ExecutionOutcome = "failed"
	ExecutionOutcomeCancelled ExecutionOutcome = "cancelled"
)

type Execution struct {
	ID        string            `json:"id"`
	Method    string            `json:"method"`
	Steps     []StepProgress    `json:"steps"`
	Variables map[string]string `json:"variables"`
	PID       int               `json:"pid,omitempty"`
	WorkDir   string            `json:"workDir,omitempty"`
	Surface   *Surface          `json:"surface,omitempty"`
	JobID     string            `json:"jobId,omitempty"`
	Holding   string            `json:"holding,omitempty"`
}

type Return struct {
	ExecutionID string            `json:"executionId,omitempty"`
	Method      string            `json:"method"`
	Outcome     ExecutionOutcome  `json:"outcome"`
	Steps       []StepProgress    `json:"steps"`
	Variables   map[string]string `json:"variables"`
	JobID       string            `json:"jobId,omitempty"`
}
