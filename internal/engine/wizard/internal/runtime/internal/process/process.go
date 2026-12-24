package process

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type Process interface {
	Identity() domainRuntime.ProcessID
	Done() <-chan struct{}
	Wait(
		ctx context.Context,
	) error
	ExitCode() int
}

type Identify func(
	pid int,
) (domainRuntime.ProcessID, error)

type Open func(
	process domainRuntime.Process,
) program.Program
