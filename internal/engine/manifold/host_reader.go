package manifold

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type HostReader interface {
	ResolveFoundArrow(
		ctx context.Context,
		namespace domain.Namespace,
	) (*domain.Arrow, []byte, string, error)
	Stars(
		ctx context.Context,
		ns domain.Namespace,
		known *int,
		checkedAt time.Time,
	) (stars *int, askedAt time.Time, err error)
}
