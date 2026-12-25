package ending

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Ending struct {
	Settler   Settler
	Switching Steering
}

func (e *Ending) OnUpdateEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if e.Switching.TakeEnd(rt) {
		return
	}
	e.Settler.OnUpdateEnded(ctx, rt)
}
