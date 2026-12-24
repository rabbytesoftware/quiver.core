package row

import (
	"cmp"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TakenBack(
	current *domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) domainRuntime.ArrowRuntime {
	stop := current.Execution
	run := *cmp.Or(stop.Stops, &domainRuntime.Execution{ID: stop.ID, Method: domain.MethodExecute, IsOver: true})
	run.ProcessID, run.Family = process.ProcessID, process.Family
	process.HasInterface = process.HasInterface || run.HasInterface() || (current.Process != nil && current.Process.HasInterface)

	next := *current
	next.State = domain.ArrowStateRunning
	next.Execution = &run
	next.Process = &process
	return next
}
