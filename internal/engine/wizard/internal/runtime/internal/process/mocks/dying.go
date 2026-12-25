package mocks

import (
	"context"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type Dying struct {
	program.Program
	Process domainRuntime.ProcessID
}

func (d Dying) Present() []domainRuntime.ProcessID {
	return []domainRuntime.ProcessID{d.Process}
}

func (Dying) Linger(
	context.Context,
	time.Duration,
	time.Duration,
	func(
		process domainRuntime.Process,
	),
) bool {
	return false
}
