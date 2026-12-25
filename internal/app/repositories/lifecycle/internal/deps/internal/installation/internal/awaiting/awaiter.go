package awaiting

import (
	"cmp"
	"context"
	"errors"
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
		order domainRuntime.RunOrder,
		ended <-chan domainRuntime.ArrowRuntime,
	) error
	AwaitLeaving(
		ctx context.Context,
		ns domain.Namespace,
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
	if err := begin(ctx, order); err != nil {
		return err
	}
	return a.AwaitEnd(ctx, order, ended)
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
		return a.AwaitEnd(ctx, installOf(ns, rt.Execution.JobID), ended)
	}
	if rt == nil {
		return refused
	}
	if rt.State.IsInstalled() {
		return nil
	}
	err = runFailure(*rt, installOf(ns, cmp.Or(rt.LastReturn, &domainRuntime.Return{}).JobID))
	if errors.Is(err, apperrors.ErrInterrupted) {
		return fmt.Errorf("%w: %w", err, refused)
	}
	return err
}

func (a *awaiter) AwaitEnd(
	ctx context.Context,
	order domainRuntime.RunOrder,
	ended <-chan domainRuntime.ArrowRuntime,
) error {
	rt, err := nextOf(ctx, ended)
	if err != nil {
		return err
	}
	if rt.LastReturn == nil || isRunOf(rt, order) {
		return runFailure(rt, order)
	}
	return a.awaitNextEnd(ctx, order)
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
	order domainRuntime.RunOrder,
) error {
	ended, stop, err := a.runtime.ListenEnded(ctx, order.Namespace)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", order.Namespace, err)
	}
	defer stop()
	rt, err := a.runtime.GetRuntime(ctx, order.Namespace)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", order.Namespace, err)
	}
	if rt == nil {
		return fmt.Errorf("run of %s: %w", order.Namespace, apperrors.ErrInterrupted)
	}
	if rt.Execution == nil {
		return runFailure(*rt, order)
	}
	return a.AwaitEnd(ctx, order, ended)
}

func installOf(
	ns domain.Namespace,
	jobID string,
) domainRuntime.RunOrder {
	return domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodInstall, JobID: jobID}
}

func isRunOf(
	rt domainRuntime.ArrowRuntime,
	order domainRuntime.RunOrder,
) bool {
	last := rt.LastReturn
	return last != nil && last.Method == order.Method && last.JobID == order.JobID
}

func runFailure(
	rt domainRuntime.ArrowRuntime,
	order domainRuntime.RunOrder,
) error {
	if isRunOf(rt, order) && rt.LastReturn.Succeeded() {
		return nil
	}
	if isRunOf(rt, order) {
		return fmt.Errorf("run of %s: %w", rt.Ref, apperrors.ErrStepFailed)
	}
	isThereAllTheSame := order.Method == domain.MethodInstall && rt.State != domain.ArrowStateAbsent
	if isThereAllTheSame {
		return nil
	}
	return fmt.Errorf("run of %s: %w", rt.Ref, apperrors.ErrInterrupted)
}

func (a *awaiter) AwaitLeaving(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := a.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	if rt == nil || rt.State != domain.ArrowStateUninstalling {
		return nil
	}
	return a.runtime.AwaitUninstalled(ctx, ns)
}
