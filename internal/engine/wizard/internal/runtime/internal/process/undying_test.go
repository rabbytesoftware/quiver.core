package process

import (
	"context"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type undying struct {
	program.Program
	process domainRuntime.ProcessID
}

func openUndying(
	process domainRuntime.Process,
) program.Program {
	return undying{Program: open(process), process: process.ProcessID}
}

func (undying) Look() {}

func (u undying) Present() []domainRuntime.ProcessID {
	return []domainRuntime.ProcessID{u.process}
}

func (undying) Follow(
	ctx context.Context,
	_ time.Duration,
	_ func(
		process domainRuntime.Process,
	),
) bool {
	<-ctx.Done()
	return false
}

func (undying) Linger(
	context.Context,
	time.Duration,
	time.Duration,
	func(
		process domainRuntime.Process,
	),
) bool {
	return false
}
