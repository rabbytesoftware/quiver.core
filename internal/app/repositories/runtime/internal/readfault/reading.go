package readfault

import (
	"context"
	"errors"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type reading struct {
	asynx.Asynx[domainRuntime.ArrowRuntime]
}

func Reading(
	runtimes asynx.Asynx[domainRuntime.ArrowRuntime],
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	return reading{Asynx: runtimes}
}

func (r reading) Get(
	ctx context.Context,
	id string,
) (domainRuntime.ArrowRuntime, error) {
	runtime, err := r.Asynx.Get(ctx, id)
	if err == nil || errors.Is(err, asynxModels.ErrNotFound) {
		return runtime, err
	}
	return runtime, Of(domain.Namespace(id), err)
}
