package ending

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Settler interface {
	OnUpdateEnded(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)
}
