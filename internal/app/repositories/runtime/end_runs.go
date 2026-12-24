package runtime

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *runtimeRepository) EndRuns(
	ctx context.Context,
	jobID string,
) error {
	if err := s.runs.End(ctx, jobID); err != nil {
		return err
	}
	names, err := s.listRuntimeAggregates(ctx)
	if err != nil {
		return fmt.Errorf("end the runs of job %s: %w", jobID, err)
	}
	for _, ns := range names {
		if err := s.stopping.Until(ctx, ns, s.overFor(ns, jobID)); err != nil {
			return fmt.Errorf("end the runs of job %s: %s: %w", jobID, ns, err)
		}
	}
	return nil
}

func (s *runtimeRepository) overFor(
	ns domain.Namespace,
	jobID string,
) func(
	ctx context.Context,
) (bool, error) {
	return func(ctx context.Context) (bool, error) { return s.isOverFor(ctx, ns, jobID) }
}

func (s *runtimeRepository) isOverFor(
	ctx context.Context,
	ns domain.Namespace,
	jobID string,
) (bool, error) {
	rt, err := s.GetRuntime(ctx, ns)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		slog.WarnContext(ctx, "runtime: whether a job runs something here can't be read", "ns", ns, "job", jobID, "err", err)
		return true, nil
	}
	return rt == nil || rt.Execution == nil || rt.Execution.JobID != jobID, nil
}
