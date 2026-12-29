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
	read := l.readAll(ctx, known)
	return slices.DeleteFunc(known, func(
		ns domain.Namespace,
	) bool {
		return read[ns] == nil || !isServiceRun(*read[ns])
	}), nil
}

func (l *runList) readAll(
	ctx context.Context,
	known []domain.Namespace,
) map[domain.Namespace]*domainRuntime.ArrowRuntime {
	read := make(map[domain.Namespace]*domainRuntime.ArrowRuntime, len(known))
	for _, ns := range known {
		rt, err := l.current(ctx, ns)
		logUnreadable(ctx, ns, err)
		if err != nil {
			continue
		}
		read[ns] = rt
	}
	return read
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
