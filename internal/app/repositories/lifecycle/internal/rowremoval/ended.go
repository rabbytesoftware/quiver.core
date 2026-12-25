package rowremoval

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Ended interface {
	Settle(
		ctx context.Context,
		ns domain.Namespace,
	) error
	GetRuntime(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	RequireEnded(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
