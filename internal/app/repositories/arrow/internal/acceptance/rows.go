package acceptance

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Rows interface {
	Versions(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
}
