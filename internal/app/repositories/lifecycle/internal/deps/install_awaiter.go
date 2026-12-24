package deps

import (
	"cmp"
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type installAwaiter struct {
	runtime Runtime
}

func (a *installAwaiter) awaitOther(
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
		return a.awaitEnd(ctx, ns, rt.Execution.JobID, ended)
	}
	if rt == nil {
		return refused
	}
	if !needsInstall(rt.State) {
		return nil
	}
	return installFailure(*rt, cmp.Or(rt.LastReturn, &domainRuntime.Return{}).JobID)
}

func (a *installAwaiter) awaitEnd(
	ctx context.Context,
	ns domain.Namespace,
	jobID string,
	ended <-chan domainRuntime.ArrowRuntime,
) error {
	rt, err := nextOf(ctx, ended)
	if err != nil {
		return err
	}
	if rt.LastReturn == nil || isInstallOf(rt, jobID) {
		return installFailure(rt, jobID)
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

func (a *installAwaiter) awaitNextEnd(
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
		return fmt.Errorf("install of %s: %w", ns, apperrors.ErrInterrupted)
	}
	if rt.Execution == nil {
		return installFailure(*rt, jobID)
	}
	return a.awaitEnd(ctx, ns, jobID, ended)
}

func isInstallOf(
	rt domainRuntime.ArrowRuntime,
	jobID string,
) bool {
	last := rt.LastReturn
	return last != nil && last.Method == domain.MethodInstall && last.JobID == jobID
}

func installFailure(
	rt domainRuntime.ArrowRuntime,
	jobID string,
) error {
	if isInstallOf(rt, jobID) && rt.LastReturn.Succeeded() {
		return nil
	}
	if isInstallOf(rt, jobID) {
		return fmt.Errorf("install of %s: %w", rt.Ref, apperrors.ErrStepFailed)
	}
	if rt.State == domain.ArrowStateAbsent {
		return fmt.Errorf("install of %s: %w", rt.Ref, apperrors.ErrInterrupted)
	}
	return nil
}
