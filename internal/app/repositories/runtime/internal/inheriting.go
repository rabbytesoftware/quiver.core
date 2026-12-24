package runtimeinternal

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Inheriting interface {
	OnRuntimeInherited(
		fn func(
			ctx context.Context,
			rt domainRuntime.ArrowRuntime,
		),
	) error
}
