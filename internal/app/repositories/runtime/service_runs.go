package runtime

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (s *runtimeRepository) ServiceRuns(
	ctx context.Context,
) (runs []domain.Namespace, err error) {
	known, err := s.listRuntimeAggregates(ctx)
	if err != nil {
		return nil, fmt.Errorf("service runs: %w", err)
	}
	for _, ns := range known {
		row, err := s.GetRuntime(ctx, ns)
		if err != nil {
			slog.WarnContext(ctx, "runtime: state unreadable, its run is not counted", "ns", ns, "err", err)
			continue
		}
		if row != nil && isServiceRun(*row) {
			runs = append(runs, ns)
		}
	}
	return runs, nil
}

func isServiceRun(
	row domainRuntime.ArrowRuntime,
) bool {
	return row.State == domain.ArrowStateRunning && row.Execution != nil && row.Execution.Service
}
