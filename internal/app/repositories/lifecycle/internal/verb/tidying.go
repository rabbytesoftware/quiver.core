package verb

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Tidying interface {
	Methods(
		ctx context.Context,
		arrow domain.Arrow,
	) ([]domain.MethodEntry, error)
	StopUnneededServices(
		ctx context.Context,
	)
	OnEndedLate(
		ctx context.Context,
	)
	OnTakenAway(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ForgetInstalled(
		ctx context.Context,
		ns domain.Namespace,
	)
}
