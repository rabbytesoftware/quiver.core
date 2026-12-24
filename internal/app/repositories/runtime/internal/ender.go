package runtimeinternal

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type ender interface {
	EndProcess(
		ctx context.Context,
		process domainRuntime.Process,
	) error
}
