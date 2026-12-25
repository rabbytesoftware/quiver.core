package keeping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Table interface {
	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	GetVersionDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}
