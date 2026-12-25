package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Drops interface {
	MarkDropped(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkNeeded(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
