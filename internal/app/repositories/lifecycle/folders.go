package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Folders interface {
	Rehome(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
		catalog func(
			ctx context.Context,
		) ([]domain.Namespace, error),
	) error
	MovedFolders() (map[domain.Namespace]domain.Namespace, error)
}
