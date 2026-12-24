package runtime

import "context"

func (s *runtimeRepository) EndRuns(
	ctx context.Context,
	jobID string,
) error {
	return s.runs.End(ctx, jobID)
}
