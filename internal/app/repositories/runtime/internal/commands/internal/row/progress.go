package row

import (
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func Pending(
	steps []domainStep.Step,
) []domainRuntime.StepProgress {
	result := make([]domainRuntime.StepProgress, len(steps))
	for i, s := range steps {
		result[i] = domainRuntime.StepProgress{
			Index:  i,
			Status: domainRuntime.StepStatusPending,
			Step:   s,
		}
	}
	return result
}

func Return(
	run domainRuntime.Execution,
	outcome domainRuntime.ExecutionOutcome,
) *domainRuntime.Return {
	return &domainRuntime.Return{
		ExecutionID:  run.ID,
		Method:       run.Method,
		Outcome:      outcome,
		Steps:        run.Steps,
		StepsSkipped: run.StepsSkipped,
		Variables:    run.Variables,
		JobID:        run.JobID,
	}
}
