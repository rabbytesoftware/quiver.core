package remnant

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Remnant interface {
	RequireFree(
		ctx context.Context,
		ns domain.Namespace,
	) error
	RequireEnded(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type remnant struct {
	current func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	processes Processes
}

func New(
	current func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error),
	processes Processes,
) Remnant {
	return &remnant{current: current, processes: processes}
}

func (r *remnant) RequireFree(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := r.current(ctx, ns)
	if err != nil {
		return fmt.Errorf("what still runs: %w", err)
	}
	if rt != nil && rt.SideRun != nil {
		return apperrors.ErrMethodRunning
	}
	return r.requireEnded(ns, rt)
}

func (r *remnant) RequireEnded(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := r.current(ctx, ns)
	if err != nil {
		return fmt.Errorf("what the last run left: %w", err)
	}
	return r.requireEnded(ns, rt)
}

func (r *remnant) requireEnded(
	ns domain.Namespace,
	rt *domainRuntime.ArrowRuntime,
) error {
	if rt == nil {
		return nil
	}
	for _, process := range rt.Unended {
		if living := r.processes.Living(process); living != nil {
			return apperrors.NewProgramLeft(ns, living.PID)
		}
	}
	return nil
}
