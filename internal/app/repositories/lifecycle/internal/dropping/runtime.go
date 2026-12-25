package dropping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runtime interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	YieldNames(
		ctx context.Context,
		ns domain.Namespace,
	) error
	RegainNames(
		ctx context.Context,
		ns domain.Namespace,
		from []domain.Namespace,
	) error
}
