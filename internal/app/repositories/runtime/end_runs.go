package runtime

import (
	"context"
	"fmt"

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
		if err := s.awaitEndOf(ctx, ns, jobID); err != nil {
			return fmt.Errorf("end the runs of job %s: %w", jobID, err)
		}
	}
	return nil
}

func (s *runtimeRepository) awaitEndOf(
	ctx context.Context,
	ns domain.Namespace,
	jobID string,
) error {
	ended, stop, err := s.ListenEnded(ctx, ns)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", ns, err)
	}
	defer stop()
	rt, err := s.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	if rt == nil || rt.Execution == nil || rt.Execution.JobID != jobID {
		return nil
	}
	select {
	case <-ended:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
