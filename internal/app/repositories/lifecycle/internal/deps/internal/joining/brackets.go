package joining

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Brackets interface {
	Open(
		ctx context.Context,
		ns domain.Namespace,
	) (func(), error)
}
