package runtimeinternal

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type processes interface {
	ender
	IsTaken(
		pid int,
	) bool
	Recognise(
		ctx context.Context,
		request wizardPkg.RecogniseRequest,
	) (domainRuntime.Process, wizardPkg.Recognition)
	IsSameProcess(
		process domainRuntime.ProcessID,
	) bool
}
