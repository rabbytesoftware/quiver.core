package expose

import (
	"context"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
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
	_ domainstep.YieldStep,
) error {
	return h.names.Yield(ctx, req.WorkDir)
}
