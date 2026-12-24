package commands

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

func carried(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	if current == nil {
		return domainRuntime.ArrowRuntime{}
	}
	return *current
}

func returnOf(
	run domainRuntime.Execution,
	outcome domainRuntime.ExecutionOutcome,
) *domainRuntime.Return {
	return &domainRuntime.Return{
		ExecutionID: run.ID,
		Method:      run.Method,
		Outcome:     outcome,
		Steps:       run.Steps,
		Variables:   run.Variables,
	}
}
