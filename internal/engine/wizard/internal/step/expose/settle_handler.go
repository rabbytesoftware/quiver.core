package expose

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step/naming"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

type SettleHandler struct {
	names shelf.Names
}

func NewSettleHandler(
	names shelf.Names,
) *SettleHandler {
	return &SettleHandler{names: names}
}

func (h *SettleHandler) Execute(
	ctx context.Context,
	req wizstep.Request,
	_ naming.Settle,
) error {
	return h.names.Settle(ctx, req.WorkDir)
}
