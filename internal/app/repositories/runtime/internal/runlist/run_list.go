package runlist

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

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
	known, err := l.known(ctx)
	if err != nil {
		return nil, fmt.Errorf("service runs: %w", err)
	}
	found, unreadable := l.matching(ctx, known, isServiceRun)
	if unreadable != nil {
		slog.WarnContext(ctx, "runtime: state unreadable, not counted as a service", "err", unreadable)
	}
	return found, nil
}

func (l *runList) JobRuns(
	ctx context.Context,
	jobID string,
) ([]domain.Namespace, error) {
	known, err := l.known(ctx)
	if err != nil {
		return nil, fmt.Errorf("job runs: %w", err)
	}
	found, unreadable := l.matching(ctx, known, func(
		rt domainRuntime.ArrowRuntime,
	) bool {
		return rt.Execution != nil && rt.Execution.JobID == jobID
	})
	if unreadable != nil {
		return nil, fmt.Errorf("job runs: %w", unreadable)
	}
	return found, nil
}

func (l *runList) matching(
	ctx context.Context,
	known []domain.Namespace,
	isWanted func(
		rt domainRuntime.ArrowRuntime,
	) bool,
) (found []domain.Namespace, unreadable error) {
	for _, ns := range known {
		rt, err := l.read(ctx, ns)
		unreadable = errors.Join(unreadable, err)
		isFound := rt != nil && isWanted(*rt)
		if !isFound {
			continue
		}
		found = append(found, ns)
	}
	return found, unreadable
}

func (l *runList) read(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	rt, err := l.current(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ns, err)
	}
	return rt, nil
}

func isServiceRun(
	rt domainRuntime.ArrowRuntime,
) bool {
	return rt.State == domain.ArrowStateRunning && rt.Execution != nil && rt.Execution.Service
}
