package runner

import (
	"context"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

type dispatchFn func(
	ctx context.Context,
	req wizstep.Request,
	s domainstep.Step,
) error
