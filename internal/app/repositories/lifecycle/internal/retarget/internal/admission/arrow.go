package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	Exists(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	RequireAccepted(
		ctx context.Context,
		ns domain.Namespace,
		version *domain.Arrow,
	) error
}
