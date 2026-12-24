package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	installation.Arrow

	ListRows(
		ctx context.Context,
	) ([]domain.Namespace, error)
	ResolveCatalogued(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	ListRepository(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
