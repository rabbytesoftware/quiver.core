package reach

import (
	"cmp"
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
	ctx context.Context,
	kind domainstep.SignalKind,
	patience time.Duration,
) error {
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(patience, models.SignalPatience))
	defer cancel()
	return r.program.Signal(ctx, kind)
}
