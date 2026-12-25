package strategies

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type Strategy interface {
	Name() string
	Available(
		ctx context.Context,
	) bool
	Forward(
		ctx context.Context,
		port int,
		protocol netbridge.Protocol,
		lease time.Duration,
	) (granted time.Duration, err error)
	Reverse(
		ctx context.Context,
		port int,
		protocol netbridge.Protocol,
	) error
}
