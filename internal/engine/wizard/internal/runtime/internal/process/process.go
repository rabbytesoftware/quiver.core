package process

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Process interface {
	Done() <-chan struct{}
	Wait(
		ctx context.Context,
		moved func(
			process domainRuntime.Process,
		),
	) error
	ExitCode() int
	Left() []domainRuntime.ProcessID
}
