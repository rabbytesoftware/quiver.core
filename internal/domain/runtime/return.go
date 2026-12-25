package runtime

type Return struct {
	ExecutionID  string            `json:"executionId,omitempty"`
	Method       string            `json:"method"`
	Outcome      ExecutionOutcome  `json:"outcome"`
	Steps        []StepProgress    `json:"steps"`
	StepsSkipped bool              `json:"stepsSkipped,omitempty"`
	Variables    map[string]string `json:"variables"`
	JobID        string            `json:"jobId,omitempty"`
}

func (r *Return) Succeeded() bool {
	return r != nil && r.Outcome == ExecutionOutcomeSuccess
}
