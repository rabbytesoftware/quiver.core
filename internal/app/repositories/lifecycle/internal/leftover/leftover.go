package leftover

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Leftover interface {
	Lives(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error)
	Running(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domain.Namespace, error)
}

type leftover struct {
	runtime Runtime
	deps    Deps
}

func New(
	runtime Runtime,
	deps Deps,
) Leftover {
	return &leftover{runtime: runtime, deps: deps}
}

func (l *leftover) Lives(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error) {
	living, unread, err := l.runtime.JobRuns(ctx, job.ID)
	if err != nil {
		return false, fmt.Errorf("find what lives of %s: %w", job.ID, err)
	}
	if len(living) > 0 {
		return true, nil
	}
	return l.isAmong(ctx, job, unread)
}

func (l *leftover) Running(
	ctx context.Context,
	job downloadjob.Job,
) ([]domain.Namespace, error) {
	living, unread, err := l.runtime.JobRuns(ctx, job.ID)
	if err != nil {
		return nil, fmt.Errorf("find what lives of %s: %w", job.ID, err)
	}
	unknown := []error{}
	for _, ns := range unread {
		runs, err := l.runs(ctx, ns, job)
		unknown = append(unknown, passing(err))
		if !runs {
			continue
		}
		living = append(living, ns)
	}
	return living, errors.Join(unknown...)
}

func passing(
	err error,
) error {
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		return nil
	}
	return err
}

func (l *leftover) isAmong(
	ctx context.Context,
	job downloadjob.Job,
	unread []domain.Namespace,
) (bool, error) {
	if len(unread) == 0 {
		return false, nil
	}
	needs, err := l.deps.Needs(ctx, job.Namespace)
	if err != nil {
		slog.WarnContext(ctx, "leftover: what a job needs isn't known, so every row that can't be read may be one of them",
			"job", job.ID, "ns", job.Namespace, "err", err)
		needs = unread
	}
	for _, ns := range append([]domain.Namespace{job.Namespace}, needs...) {
		if !slices.Contains(unread, ns) {
			continue
		}
		if runs, err := l.runs(ctx, ns, job); err != nil || runs {
			return runs, err
		}
	}
	return false, nil
}

func (l *leftover) runs(
	ctx context.Context,
	ns domain.Namespace,
	job downloadjob.Job,
) (bool, error) {
	rt, err := l.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("does %s still live: %w", job.ID, err)
	}
	return rt != nil && rt.Execution != nil && rt.Execution.JobID == job.ID, nil
}
