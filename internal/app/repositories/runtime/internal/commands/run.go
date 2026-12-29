package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func withRun(
	current *domainRuntime.ArrowRuntime,
	run domainRuntime.Execution,
) domainRuntime.ArrowRuntime {
	next := *current
	if current.Execution.ID == run.ID {
		next.Execution = &run
		return next
	}
	stop := *current.Execution
	stop.Stops = &run
	next.Execution = &stop
	return next
}

func withoutProgram(
	current *domainRuntime.ArrowRuntime,
	run domainRuntime.Execution,
) domainRuntime.ArrowRuntime {
	if hasNoneOfItsOwn(current, run) {
		return withRun(current, run)
	}
	ended := run.ProcessID
	run.Family = domainRuntime.Family{}

	next := withRun(current, run)
	if next.Process != nil && next.Process.ProcessID == ended {
		next.Process = nil
	}
	return next
}

func hasNoneOfItsOwn(
	current *domainRuntime.ArrowRuntime,
	run domainRuntime.Execution,
) bool {
	isTheStop := run.Method == domain.MethodStop
	return isTheStop && current.Process != nil && current.Process.ProcessID == run.ProcessID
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
