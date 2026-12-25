package dropping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Keeping interface {
	IsWanted(
		ctx context.Context,
		arrow domain.Arrow,
	) (bool, error)
}
