package patience

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Patient interface {
	StillAsked(
		ns domain.Namespace,
	) error

	Snapshot(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RefSnapshot, error)

	ResolveFoundArrow(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, []byte, string, error)
}

func New(
	manifests source,
) Patient {
	return &patient{source: manifests, waits: throttle.NewWaits(time.Minute)}
}
