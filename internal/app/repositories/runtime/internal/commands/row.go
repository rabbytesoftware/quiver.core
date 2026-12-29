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
	run.Family = process.Family
	process.HasInterface = process.HasInterface || run.HasInterface() || (current.Process != nil && current.Process.HasInterface)

	next := *current
	next.State = domain.ArrowStateRunning
	next.Execution = &run
	next.Process = &process
	return next
}

func carried(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	if current == nil {
		return domainRuntime.ArrowRuntime{}
	}
	return *current
}

func detached(
	current *domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) domainRuntime.ArrowRuntime {
	next := *current
	next.State = domain.ArrowStateDetached
	next.Execution = nil
	next.Process = &process
	return next
}
