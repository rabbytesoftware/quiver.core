//go:build darwin || linux

package process

import (
	"context"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type dying struct {
	program.Program
	started domainRuntime.ProcessID
}

func (dying) Linger(
	context.Context,
	time.Duration,
	time.Duration,
	func(
		process domainRuntime.Process,
	),
) bool {
	return false
}

func (d dying) Present() []domainRuntime.ProcessID {
	return []domainRuntime.ProcessID{d.started}
}
