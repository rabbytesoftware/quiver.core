package installation

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Releases interface {
	CheckAvailable(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Available, error)
	TargetUnmoved(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (bool, error)
	Advance(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
}
