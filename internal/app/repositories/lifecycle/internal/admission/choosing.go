package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Choosing interface {
	Choose(
		ctx context.Context,
		ns domain.Namespace,
	) (release domain.Arrow, parent domain.Namespace, err error)
	Stands(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
}
