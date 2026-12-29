package runtimeinternal

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type processes interface {
	EndProcess(
		ctx context.Context,
		process domainRuntime.Process,
	) error
	IsTaken(
		pid int,
	) bool
	Living(
		process domainRuntime.Process,
	) *domainRuntime.Process
}
