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
	) (living, unread []domain.Namespace, err error)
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
	found, _, err := l.matching(ctx, isServiceRun)
	if err != nil {
		return nil, fmt.Errorf("service runs: %w", err)
	}
	return found, nil
}

func (l *runList) JobRuns(
	ctx context.Context,
	jobID string,
) (living, unread []domain.Namespace, err error) {
	living, unread, err = l.matching(ctx, func(
		rt domainRuntime.ArrowRuntime,
	) bool {
		return rt.Execution != nil && rt.Execution.JobID == jobID
	})
	if err != nil {
		return nil, nil, fmt.Errorf("job runs: %w", err)
	}
	return living, unread, nil
}

func (l *runList) matching(
	ctx context.Context,
	isWanted func(
		rt domainRuntime.ArrowRuntime,
	) bool,
) (found, unread []domain.Namespace, err error) {
	known, err := l.known(ctx)
	if err != nil {
		return nil, nil, err
	}
	read := l.readAll(ctx, known)
	unread = slices.DeleteFunc(slices.Clone(known), func(
		ns domain.Namespace,
	) bool {
		_, isRead := read[ns]
		return isRead
	})
	found = slices.DeleteFunc(known, func(
		ns domain.Namespace,
	) bool {
		return read[ns] == nil || !isWanted(*read[ns])
	})
	return found, unread, nil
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
