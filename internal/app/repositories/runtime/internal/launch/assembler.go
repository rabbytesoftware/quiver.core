package launch

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Assembler interface {
	Assemble(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) (domainRuntime.ResolvedExecution, error)
	Preview(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) (domainRuntime.ResolvedExecution, error)
}
