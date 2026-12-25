package verb

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Leaving interface {
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Dependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	RetireLeft(
		ctx context.Context,
	)
}
