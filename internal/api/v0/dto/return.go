package dto

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type ReturnDTO struct {
	ExecutionID  string            `json:"execution_id,omitempty" yaml:"execution_id,omitempty"`
	JobID        string            `json:"job_id,omitempty" yaml:"job_id,omitempty"`
	Method       string            `json:"method" yaml:"method"`
	Outcome      string            `json:"outcome" yaml:"outcome" enums:"success,failed,cancelled,unknown"`
	Variables    map[string]string `json:"variables,omitempty" yaml:"variables,omitempty"`
	Steps        []StepProgressDTO `json:"steps" yaml:"steps"`
	StepsSkipped bool              `json:"steps_skipped,omitempty" yaml:"steps_skipped,omitempty"`
}

func ReturnDTOFrom(
	r *domainRuntime.Return,
) *ReturnDTO {
	if r == nil {
		return nil
	}
	steps := make([]StepProgressDTO, len(r.Steps))
	for i, sp := range r.Steps {
		steps[i] = StepProgressDTOFrom(sp)
	}
	return &ReturnDTO{
		ExecutionID:  r.ExecutionID,
		JobID:        r.JobID,
		Method:       r.Method,
		Outcome:      string(r.Outcome),
		Variables:    r.Variables,
		Steps:        steps,
		StepsSkipped: r.StepsSkipped,
	}
}
