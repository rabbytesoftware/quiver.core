package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Index interface {
	SearchArrows(
		ctx context.Context,
		q vault.IndexQuery,
	) ([]vault.IndexRow, error)
}
