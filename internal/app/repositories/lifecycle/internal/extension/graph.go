package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Graph interface {
	LinkExtension(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error
	UnlinkExtension(
		ctx context.Context,
		extension domain.Namespace,
	) error
	HasDependents(
		ctx context.Context,
		ns domain.Namespace,
		excludeNs domain.Namespace,
	) (bool, error)
	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
}
