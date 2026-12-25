package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Standing interface {
	NeededBefore(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	InstalledVersions(
		ctx context.Context,
		arrows []domain.Namespace,
	) ([]domain.Namespace, error)
}
