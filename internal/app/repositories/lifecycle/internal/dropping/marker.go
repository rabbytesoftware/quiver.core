package dropping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Marker interface {
	MarkDropped(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkNeeded(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
