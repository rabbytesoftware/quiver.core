package row

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

func WithRun(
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

func WithoutProgram(
	current *domainRuntime.ArrowRuntime,
	run domainRuntime.Execution,
) domainRuntime.ArrowRuntime {
	ended := run.ProcessID
	run.ProcessID, run.Family = domainRuntime.ProcessID{}, domainRuntime.Family{}

	next := WithRun(current, run)
	if next.Process != nil && next.Process.ProcessID == ended {
		next.Process = nil
	}
	return next
}
