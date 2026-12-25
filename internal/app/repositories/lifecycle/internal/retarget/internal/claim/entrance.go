package claim

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Entrance interface {
	EnterName(
		op string,
		ns domain.Namespace,
	) (leave func(), err error)
	EnterNeeds(
		op string,
		arrows ...*domain.Arrow,
	) (leave func(), err error)
	RefuseHeld(
		ctx context.Context,
		op string,
		names []domain.Namespace,
	) error
}
