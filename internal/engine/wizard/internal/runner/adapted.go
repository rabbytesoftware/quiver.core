package runner

import (
	"context"
	"fmt"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

type adapted[S domainstep.Step] struct {
	handler wizstep.Handler[S]
}

func (a adapted[S]) execute(
	ctx context.Context,
	req wizstep.Request,
	s domainstep.Step,
) error {
	typed, ok := s.(S)
	if !ok {
		return fmt.Errorf("adapt: step type mismatch: expected %T, got %T", *new(S), s)
	}
	return a.handler.Execute(ctx, req, typed)
}
