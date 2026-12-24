package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const shortestCommit = 7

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
	job, err = s.settled(ctx, job)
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
	if err := s.retarget.Rename(ctx, renamed); err != nil {
		return downloadjob.Job{}, false, err
	}
	return downloadjob.Job{Namespace: renamed.Namespace, SwitchTo: renamed.SwitchTo}, false, nil
}

func (s *switcher) settled(
	ctx context.Context,
	job downloadjob.Job,
) (downloadjob.Job, error) {
	current, isWaiting, err := s.queue.Find(ctx, job.Namespace)
	if err != nil {
		return downloadjob.Job{}, err
	}
	if !isWaiting || current.Verb != downloadjob.VerbSwitch || strings.EqualFold(current.SwitchTo.String(), job.SwitchTo.String()) {
		return job, nil
	}
	if goesToCommit(current, job.SwitchTo) {
		job.SwitchTo = current.SwitchTo
		return job, nil
	}
	version, err := s.arrow.FetchVersion(ctx, job.SwitchTo)
	if err != nil {
		return downloadjob.Job{}, err
	}
	job.SwitchTo = version.Arrow.Namespace
	return job, nil
}

func goesToCommit(
	current downloadjob.Job,
	asked domain.Namespace,
) bool {
	isTheirs := func(ref string) bool {
		return len(ref) >= shortestCommit && strings.HasPrefix(current.Target.Commit, strings.ToLower(ref))
	}
	return current.SwitchTo.BareNamespace() == asked.BareNamespace() && isTheirs(current.SwitchTo.Ref()) && isTheirs(asked.Ref())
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
