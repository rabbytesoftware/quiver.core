package rowremoval

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Keeping interface {
	WhileNoneLeaves(
		work func() error,
	) error
	RequireUnneeded(
		ctx context.Context,
		ns domain.Namespace,
		family []domain.Namespace,
	) error
}
