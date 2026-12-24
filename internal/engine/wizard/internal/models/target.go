package models

import (
	"context"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type Target interface {
	Signal(
		ctx context.Context,
		kind domainstep.SignalKind,
		patience time.Duration,
	) error
}
