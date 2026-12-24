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
	Family(
		process domainRuntime.Process,
	) ([]domainRuntime.ProcessID, error)
}

func New() Proclist {
	return newSystem()
}
