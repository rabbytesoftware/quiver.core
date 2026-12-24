package joining

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Extensions interface {
	JoinParent(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
