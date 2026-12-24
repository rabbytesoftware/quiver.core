package models

import (
	"context"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const SignalPatience = 30 * time.Second

type Target interface {
	Signal(
		ctx context.Context,
		kind domainstep.SignalKind,
		patience time.Duration,
	) error
}
