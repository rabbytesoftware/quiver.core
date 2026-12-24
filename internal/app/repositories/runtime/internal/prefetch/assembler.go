package prefetch

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Assembler interface {
	Preview(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) (domainRuntime.ResolvedExecution, error)
}
