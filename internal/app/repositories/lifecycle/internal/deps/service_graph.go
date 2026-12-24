package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ServiceGraph interface {
	Services(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	ServiceDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}
