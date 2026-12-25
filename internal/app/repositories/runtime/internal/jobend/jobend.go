package jobend

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type JobEnd interface {
	EndRuns(
		ctx context.Context,
		jobID string,
	) error
}

type jobEnd struct {
	end func(
		ctx context.Context,
		jobID string,
	) error
	names func(
		ctx context.Context,
	) ([]domain.Namespace, error)
	current func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	until func(
		ctx context.Context,
		ns domain.Namespace,
		isOver func(
			ctx context.Context,
		) (bool, error),
	) error
}

func New(
	end func(
		ctx context.Context,
		jobID string,
	) error,
	names func(
		ctx context.Context,
	) ([]domain.Namespace, error),
	current func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error),
	until func(
		ctx context.Context,
		ns domain.Namespace,
		isOver func(
			ctx context.Context,
		) (bool, error),
	) error,
) JobEnd {
	return &jobEnd{end: end, names: names, current: current, until: until}
}

func (j *jobEnd) EndRuns(
	ctx context.Context,
	jobID string,
) error {
	if err := j.end(ctx, jobID); err != nil {
		return err
	}
	names, err := j.names(ctx)
	if err != nil {
		return fmt.Errorf("end the runs of job %s: %w", jobID, err)
	}
	for _, ns := range names {
		if err := j.until(ctx, ns, j.overFor(ns, jobID)); err != nil {
			return fmt.Errorf("end the runs of job %s: %s: %w", jobID, ns, err)
		}
	}
	return nil
}

func (j *jobEnd) overFor(
	ns domain.Namespace,
	jobID string,
) func(
	ctx context.Context,
) (bool, error) {
	return func(ctx context.Context) (bool, error) { return j.isOverFor(ctx, ns, jobID) }
}

func (j *jobEnd) isOverFor(
	ctx context.Context,
	ns domain.Namespace,
	jobID string,
) (bool, error) {
	rt, err := j.current(ctx, ns)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		slog.WarnContext(ctx, "runtime: whether a job runs something here can't be read", "ns", ns, "job", jobID, "err", err)
		return true, nil
	}
	return rt == nil || rt.Execution == nil || rt.Execution.JobID != jobID, nil
}
