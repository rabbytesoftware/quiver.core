package deps

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) awaitOther(
	ctx context.Context,
	ns domain.Namespace,
	ended <-chan domainRuntime.ArrowRuntime,
	refused error,
) error {
	rt, err := d.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	if rt != nil && rt.Execution != nil {
		return d.awaitEnd(ctx, ns, rt.Execution.JobID, ended)
	}
	if rt == nil || needsInstall(rt.State) {
		return refused
	}
	return nil
}

func (d *deps) awaitEnd(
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
	return d.awaitNextEnd(ctx, ns, jobID)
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

func (d *deps) awaitNextEnd(
	ctx context.Context,
	ns domain.Namespace,
	jobID string,
) error {
	ended, stop, err := d.runtime.ListenEnded(ctx, ns)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", ns, err)
	}
	defer stop()
	rt, err := d.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	if rt == nil {
		return fmt.Errorf("install of %s: %w", ns, apperrors.ErrInterrupted)
	}
	if rt.Execution == nil {
		return installFailure(*rt)
	}
	return d.awaitEnd(ctx, ns, jobID, ended)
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
	if rt.LastReturn == nil || rt.LastReturn.Outcome == domainRuntime.ExecutionOutcomeSuccess {
		return nil
	}
	return fmt.Errorf("install of %s: %w", rt.Ref, apperrors.ErrStepFailed)
}
