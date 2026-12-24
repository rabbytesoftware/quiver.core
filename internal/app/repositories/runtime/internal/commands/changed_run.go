package commands

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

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
