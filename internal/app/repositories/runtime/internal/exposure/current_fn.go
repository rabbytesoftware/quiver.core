package exposure

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type CurrentFn func(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error)
