package measuring

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Rows interface {
	ResolveCatalogued(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
}
