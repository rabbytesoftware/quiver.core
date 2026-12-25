package dropping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Names interface {
	YieldNames(
		ctx context.Context,
		ns domain.Namespace,
	) error
	RegainNames(
		ctx context.Context,
		ns domain.Namespace,
		from []domain.Namespace,
	) error
	SettleNames(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
