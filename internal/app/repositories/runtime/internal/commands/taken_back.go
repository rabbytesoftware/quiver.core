package commands

import (
	"cmp"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func takenBack(
	current *domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) domainRuntime.ArrowRuntime {
	stop := current.Execution
	run := *cmp.Or(stop.Stops, &domainRuntime.Execution{ID: stop.ID, Method: domain.MethodExecute, IsOver: true})
	run.ProcessID, run.Group = process.ProcessID, process.Group
	process.HasInterface = process.HasInterface || run.HasInterface() || (current.Process != nil && current.Process.HasInterface)

	next := *current
	next.State = domain.ArrowStateRunning
	next.Execution = &run
	next.Process = &process
	return next
}
