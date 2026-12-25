package mocks

import (
	"context"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type Undying struct {
	program.Program
	Process domainRuntime.ProcessID
}

func (Undying) Look() {}

func (u Undying) Present() []domainRuntime.ProcessID {
	return []domainRuntime.ProcessID{u.Process}
}

func (Undying) Follow(
	ctx context.Context,
	_ time.Duration,
	_ func(
		process domainRuntime.Process,
	),
) bool {
	<-ctx.Done()
	return false
}

func (Undying) Linger(
	context.Context,
	time.Duration,
	time.Duration,
	func(
		process domainRuntime.Process,
	),
) bool {
	return false
}
