package expose

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step/naming"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

type YieldHandler struct {
	names shelf.Names
}

func NewYieldHandler(
	names shelf.Names,
) *YieldHandler {
	return &YieldHandler{names: names}
}

func (h *YieldHandler) Execute(
	ctx context.Context,
	req wizstep.Request,
	_ naming.Yield,
) error {
	return h.names.Yield(ctx, req.WorkDir)
}
