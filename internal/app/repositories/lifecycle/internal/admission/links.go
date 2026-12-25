package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Links interface {
	LinkExtension(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error
	UnlinkExtension(
		ctx context.Context,
		extension domain.Namespace,
	) error
	ParentOf(
		ctx context.Context,
		extension domain.Namespace,
	) (parent domain.Namespace, linked bool, err error)
}
