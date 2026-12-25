package store

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Rows interface {
	ListRows(
		ctx context.Context,
	) ([]domain.Namespace, error)
}
