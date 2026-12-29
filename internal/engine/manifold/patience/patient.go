package patience

import (
	"context"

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
