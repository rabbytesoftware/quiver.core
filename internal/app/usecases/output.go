package usecases

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimerepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type OutputUsecase interface {
	Read(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		lines int,
	) (models.Output, error)
	Follow(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		lines int,
	) (models.OutputFeed, error)
}

type outputUsecase struct {
	runtimes RuntimeUsecase
	runtime  runtimerepo.Runtime
}

func NewOutputUsecase(
	runtimes RuntimeUsecase,
	runtime runtimerepo.Runtime,
) OutputUsecase {
	return &outputUsecase{runtimes: runtimes, runtime: runtime}
}

func (u *outputUsecase) Read(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	lines int,
) (models.Output, error) {
	rt, err := u.runtimes.GetRuntime(ctx, ns)
	if err != nil {
		return models.Output{}, fmt.Errorf("output of %s: %w", ns, err)
	}
	return u.runtime.ReadOutput(ctx, rt.Ref, method, lines)
}

func (u *outputUsecase) Follow(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	lines int,
) (models.OutputFeed, error) {
	rt, err := u.runtimes.GetRuntime(ctx, ns)
	if err != nil {
		return models.OutputFeed{}, fmt.Errorf("output of %s: %w", ns, err)
	}
	return u.runtime.FollowOutput(ctx, rt.Ref, method, lines)
}
