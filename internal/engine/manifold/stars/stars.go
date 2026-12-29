package stars

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Stars interface {
	Stars(
		ctx context.Context,
		ns domain.Namespace,
		known *int,
		checkedAt time.Time,
	) (stars *int, askedAt time.Time, err error)
}
