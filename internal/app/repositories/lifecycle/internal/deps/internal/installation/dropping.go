package installation

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dropping interface {
	MarkBrought(
		ctx context.Context,
		ns domain.Namespace,
	) error
	HoldLook() (release func())
}
