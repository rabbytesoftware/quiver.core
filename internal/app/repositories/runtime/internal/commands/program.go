package commands

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

func withoutProgram(
	current *domainRuntime.ArrowRuntime,
	run domainRuntime.Execution,
) domainRuntime.ArrowRuntime {
	ended := run.ProcessID
	run.ProcessID = domainRuntime.ProcessID{}

	next := withRun(current, run)
	if next.Process != nil && next.Process.ProcessID == ended {
		next.Process = nil
	}
	return next
}
