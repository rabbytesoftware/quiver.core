package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Look interface {
	HoldLook() (release func())
	MeantBy(
		ctx context.Context,
		arrow domain.Arrow,
	) ([]domain.Namespace, error)
}
