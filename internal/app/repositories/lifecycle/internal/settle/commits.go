package settle

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Commits interface {
	Begin(
		ns domain.Namespace,
	) bool
	Done(
		ns domain.Namespace,
	)
	InFlight(
		ns domain.Namespace,
	) bool
	IsDraining() bool
	Bound(
		parent context.Context,
		timeout time.Duration,
	) (context.Context, context.CancelFunc)
}
