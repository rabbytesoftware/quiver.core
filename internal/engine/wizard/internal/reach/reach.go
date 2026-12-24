package reach

import (
	"context"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type reach struct {
	program runtime.Program
}

func New(
	program runtime.Program,
) models.Target {
	return reach{program: program}
}

func (r reach) Signal(
	_ context.Context,
	kind domainstep.SignalKind,
	_ time.Duration,
) error {
	return r.program.Signal(kind)
}
