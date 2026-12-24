package runlist

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RunList interface {
	ServiceRuns(
		ctx context.Context,
	) ([]domain.Namespace, error)
	JobRuns(
		ctx context.Context,
		jobID string,
	) ([]domain.Namespace, error)
}

type runList struct {
	known func(
		ctx context.Context,
	) ([]domain.Namespace, error)
	current func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
}

func New(
	known func(
		ctx context.Context,
	) ([]domain.Namespace, error),
	current func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error),
) RunList {
	return &runList{known: known, current: current}
}

func (l *runList) ServiceRuns(
	ctx context.Context,
) ([]domain.Namespace, error) {
	return l.matching(ctx, isServiceRun)
}

func (l *runList) JobRuns(
	ctx context.Context,
	jobID string,
) ([]domain.Namespace, error) {
	return l.matching(ctx, func(
		rt domainRuntime.ArrowRuntime,
	) bool {
		return rt.Execution != nil && rt.Execution.JobID == jobID
	})
}

func (l *runList) matching(
	ctx context.Context,
	isWanted func(
		rt domainRuntime.ArrowRuntime,
	) bool,
) ([]domain.Namespace, error) {
	known, err := l.known(ctx)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	return slices.DeleteFunc(known, func(
		ns domain.Namespace,
	) bool {
		rt, err := l.current(ctx, ns)
		logUnreadable(ctx, ns, err)
		return err != nil || rt == nil || !isWanted(*rt)
	}), nil
}

func logUnreadable(
	ctx context.Context,
	ns domain.Namespace,
	err error,
) {
	if err != nil {
		slog.WarnContext(ctx, "runtime: state unreadable, its run is not counted", "ns", ns, "err", err)
	}
}

func isServiceRun(
	rt domainRuntime.ArrowRuntime,
) bool {
	return rt.State == domain.ArrowStateRunning && rt.Execution != nil && rt.Execution.Service
}
