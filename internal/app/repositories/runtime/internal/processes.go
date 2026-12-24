package runtimeinternal

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type processes interface {
	ender
	IsTaken(
		pid int,
	) bool
	IsSameProcess(
		process domainRuntime.ProcessID,
	) bool
}
