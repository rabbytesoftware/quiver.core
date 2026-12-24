package leftover

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Leftover interface {
	Lives(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error)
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
	return false, l.requireNone(ctx, job, unread)
}

func (l *leftover) requireNone(
	ctx context.Context,
	job downloadjob.Job,
	unread []domain.Namespace,
) error {
	if len(unread) == 0 {
		return nil
	}
	needs, err := l.deps.Needs(ctx, job.Namespace)
	if err != nil {
		slog.WarnContext(ctx, "leftover: what a job needs isn't known, so every row that can't be read may be one of them",
			"job", job.ID, "ns", job.Namespace, "err", err)
		needs = unread
	}
	return l.requireRead(ctx, job, append([]domain.Namespace{job.Namespace}, needs...), unread)
}

func (l *leftover) requireRead(
	ctx context.Context,
	job downloadjob.Job,
	wanted []domain.Namespace,
	unread []domain.Namespace,
) error {
	for _, ns := range wanted {
		if !slices.Contains(unread, ns) {
			continue
		}
		if _, err := l.runtime.GetRuntime(ctx, ns); err != nil {
			return fmt.Errorf("does %s still live: %w", job.ID, err)
		}
	}
	return nil
}
