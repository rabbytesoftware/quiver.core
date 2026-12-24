package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type OwnRow interface {
	IsOwn(
		ns domain.Namespace,
	) bool
	Follow(
		ctx context.Context,
		channel string,
	) error
}
