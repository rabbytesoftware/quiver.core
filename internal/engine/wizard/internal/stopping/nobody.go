package stopping

import (
	"context"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type nobody struct{}

func (nobody) Signal(
	context.Context,
	domainstep.SignalKind,
	time.Duration,
) error {
	return nil
}
