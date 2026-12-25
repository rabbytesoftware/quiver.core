package placing

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Runtime interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	Prepare(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	RequireEnded(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
