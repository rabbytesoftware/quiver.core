package lifecycle

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type switcher struct {
	*enqueuer

	retarget retarget.Retarget
}

func (s *switcher) Switch(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	job, err = s.asked(ctx, ns, selector, vars)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	renamed := downloadjob.Job{}
	job, queued, err = s.enqueue(ctx, job, func(
		ctx context.Context,
		job downloadjob.Job,
	) (downloadjob.Job, bool, error) {
		planned, isInstalled, err := s.retarget.Plan(ctx, job)
		renamed = planned
		return planned, isInstalled, err
	})
	if err != nil || queued {
		return job, queued, err
	}
	return downloadjob.Job{}, false, s.retarget.Rename(ctx, renamed)
}

func (s *switcher) asked(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (downloadjob.Job, error) {
	to := ns.BareNamespace().WithRef(selector)
	if selector == "" || to.Validate() != nil {
		return downloadjob.Job{}, fmt.Errorf("%q names no version: %w", selector, apperrors.ErrInvalidNamespace)
	}
	row, err := s.rowOf(ctx, ns)
	if err != nil {
		return downloadjob.Job{}, err
	}
	return downloadjob.Job{Namespace: row, Verb: downloadjob.VerbSwitch, SwitchTo: to, Variables: vars}, nil
}

func (s *switcher) rowOf(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	row, err := s.arrow.ResolveCatalogued(ctx, ns)
	if !errors.Is(err, apperrors.ErrNotFound) {
		return row, err
	}
	job, isWaiting, findErr := s.queue.Find(ctx, ns)
	if findErr != nil || !isWaiting {
		return "", errors.Join(err, findErr)
	}
	return job.Namespace, nil
}
