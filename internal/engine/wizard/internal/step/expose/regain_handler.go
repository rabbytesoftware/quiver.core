package expose

import (
	"context"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

type RegainHandler struct {
	names shelf.Names
}

func NewRegainHandler(
	names shelf.Names,
) *RegainHandler {
	return &RegainHandler{names: names}
}

func (h *RegainHandler) Execute(
	ctx context.Context,
	req wizstep.Request,
	s domainstep.RegainStep,
) error {
	return h.names.Regain(ctx, req.WorkDir, s.From)
}
