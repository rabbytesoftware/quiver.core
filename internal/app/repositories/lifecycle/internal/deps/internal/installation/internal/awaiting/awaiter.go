package awaiting

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Awaiter interface {
	RunAwaited(
		ctx context.Context,
		order domainRuntime.RunOrder,
		begin func(
			ctx context.Context,
			order domainRuntime.RunOrder,
		) error,
	) error
	AwaitOther(
		ctx context.Context,
		ns domain.Namespace,
		ended <-chan domainRuntime.ArrowRuntime,
		refused error,
	) error
	AwaitEnd(
		ctx context.Context,
		ns domain.Namespace,
		jobID string,
		ended <-chan domainRuntime.ArrowRuntime,
	) error
}

type awaiter struct {
	runtime Runtime
}

func NewAwaiter(
	runtime Runtime,
) Awaiter {
	return &awaiter{runtime: runtime}
}

func (a *awaiter) RunAwaited(
	ctx context.Context,
	order domainRuntime.RunOrder,
	begin func(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error,
) error {
	ended, stop, err := a.runtime.ListenEnded(ctx, order.Namespace)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", order.Namespace, err)
	}
	defer stop()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := begin(context.WithoutCancel(ctx), order); err != nil {
		return err
	}
	return a.AwaitEnd(ctx, order.Namespace, order.JobID, ended)
}

func (a *awaiter) AwaitOther(
	ctx context.Context,
	ns domain.Namespace,
	ended <-chan domainRuntime.ArrowRuntime,
	refused error,
) error {
	rt, err := a.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	if rt != nil && rt.Execution != nil {
		return a.AwaitEnd(ctx, ns, rt.Execution.JobID, ended)
	}
	if rt == nil || !rt.State.IsInstalled() {
		return refused
	}
	return nil
}

func (a *awaiter) AwaitEnd(
	ctx context.Context,
	ns domain.Namespace,
	jobID string,
	ended <-chan domainRuntime.ArrowRuntime,
) error {
	rt, err := nextOf(ctx, ended)
	if err != nil {
		return err
	}
	if isInstallOf(rt, jobID) {
		return installFailure(rt)
	}
	return a.awaitNextEnd(ctx, ns, jobID)
}

func nextOf(
	ctx context.Context,
	ended <-chan domainRuntime.ArrowRuntime,
) (domainRuntime.ArrowRuntime, error) {
	select {
	case rt := <-ended:
		return rt, nil
	case <-ctx.Done():
		return domainRuntime.ArrowRuntime{}, ctx.Err()
	}
}

func (a *awaiter) awaitNextEnd(
	ctx context.Context,
	ns domain.Namespace,
	jobID string,
) error {
	ended, stop, err := a.runtime.ListenEnded(ctx, ns)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", ns, err)
	}
	defer stop()
	rt, err := a.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	if rt == nil {
		return fmt.Errorf("run of %s: %w", ns, apperrors.ErrInterrupted)
	}
	if rt.Execution == nil {
		return installFailure(*rt)
	}
	return a.AwaitEnd(ctx, ns, jobID, ended)
}

func isInstallOf(
	rt domainRuntime.ArrowRuntime,
	jobID string,
) bool {
	return rt.LastReturn == nil || rt.LastReturn.JobID == jobID
}

func installFailure(
	rt domainRuntime.ArrowRuntime,
) error {
	if rt.LastReturn == nil || rt.LastReturn.Succeeded() {
		return nil
	}
	return fmt.Errorf("run of %s: %w", rt.Ref, apperrors.ErrStepFailed)
}
