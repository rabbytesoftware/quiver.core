package stopping

import (
	"context"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type stranger struct {
	program runtime.Program
}

func (s stranger) Signal(
	context.Context,
	domainstep.SignalKind,
	time.Duration,
) error {
	s.program.Look()
	if s.program.Left() == nil {
		return nil
	}
	return ErrNotRecognised
}
