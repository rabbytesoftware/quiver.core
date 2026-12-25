package keeping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Marker interface {
	MarkUserInstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
