package proclist

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Proclist interface {
	List(
		ctx context.Context,
	) ([]Entry, error)
	Identify(
		pid int,
	) (domainRuntime.ProcessID, error)
	IsRunning(
		process domainRuntime.ProcessID,
	) bool
	Describe(
		processes []domainRuntime.ProcessID,
	) []Entry
	Family(
		process domainRuntime.Process,
		known []domainRuntime.ProcessID,
	) ([]domainRuntime.ProcessID, error)
}

func New() Proclist {
	return newSystem()
}
