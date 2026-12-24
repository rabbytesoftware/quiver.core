package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type updateEnd struct {
	settler   settle.Settler
	switching retarget.Retarget
}

func (e *updateEnd) OnUpdateEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if e.switching.TakeEnd(rt) {
		return
	}
	e.settler.OnUpdateEnded(ctx, rt)
}
