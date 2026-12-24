package process

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type quietlyOver struct {
	context.Context
}

func (quietlyOver) Done() <-chan struct{} {
	return nil
}

type undying struct {
	program.Program
	process domainRuntime.ProcessID
}

func openUndying(
	process domainRuntime.Process,
) program.Program {
	return undying{process: process.ProcessID}
}

func (undying) Look() {}

func (u undying) Present() []domainRuntime.ProcessID {
	return []domainRuntime.ProcessID{u.process}
}
