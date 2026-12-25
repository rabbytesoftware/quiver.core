package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Exclusion interface {
	HoldLook() (release func())
	TakeTurns(
		ctx context.Context,
		lost []domain.Namespace,
	) (done func(), err error)
}
