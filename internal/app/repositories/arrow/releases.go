package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Releases interface {
	NewestAccepted(
		ctx context.Context,
		ns domain.Namespace,
		accepts func(extension domain.Arrow) bool,
	) (*domain.Arrow, error)
}
