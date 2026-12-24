package runtimeinternal

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type processes interface {
	EndProcess(
		ctx context.Context,
		process domainRuntime.Process,
	) error
	IsTaken(
		pid int,
	) bool
	Recognise(
		ctx context.Context,
		request wizardPkg.RecogniseRequest,
	) (domainRuntime.Process, bool)
	Living(
		process domainRuntime.Process,
	) *domainRuntime.Process
}
