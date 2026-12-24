package familylinks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type States interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
}
