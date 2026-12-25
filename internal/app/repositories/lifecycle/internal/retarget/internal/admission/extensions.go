package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Extensions interface {
	RequireNoneStranded(
		ctx context.Context,
		parent domain.Namespace,
		target *domain.Arrow,
	) error
}
