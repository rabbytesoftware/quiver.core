package wizard

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type Processes interface {
	IsTaken(
		pid int,
	) bool
	Living(
		process domainRuntime.Process,
	) *domainRuntime.Process
}

func (w *wizard) IsTaken(
	pid int,
) bool {
	return w.runtime.IsTaken(pid)
}

func (w *wizard) Living(
	process domainRuntime.Process,
) *domainRuntime.Process {
	return w.runtime.Living(process)
}
