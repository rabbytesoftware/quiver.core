package serviceruns

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func ServiceRuns(
	ctx context.Context,
	list func(ctx context.Context) ([]domain.Namespace, error),
	current func(ctx context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error),
) ([]domain.Namespace, error) {
	known, err := list(ctx)
	if err != nil {
		return nil, fmt.Errorf("service runs: %w", err)
	}
	return slices.DeleteFunc(known, func(ns domain.Namespace) bool {
		rt, err := current(ctx, ns)
		logUnreadable(ctx, ns, err)
		return !isServiceRun(rt)
	}), nil
}

func logUnreadable(
	ctx context.Context,
	ns domain.Namespace,
	err error,
) {
	if err != nil {
		slog.WarnContext(ctx, "runtime: state unreadable, not counted as a service", "ns", ns, "err", err)
	}
}

func isServiceRun(
	rt *domainRuntime.ArrowRuntime,
) bool {
	return rt != nil && rt.State == domain.ArrowStateRunning && rt.Execution != nil && rt.Execution.Service
}
