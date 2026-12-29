package storage

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Listing interface {
	FindRepository(
		ctx context.Context,
		repository string,
	) ([]domain.Arrow, error)
}
