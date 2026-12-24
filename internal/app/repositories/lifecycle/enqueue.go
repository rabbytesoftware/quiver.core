package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type planJob func(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (target domain.Available, needed bool, err error)

func (l *lifecycle) Install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	ns, err = l.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("install: %w", err)
	}
	if err := l.deps.MarkWanted(ctx, ns); err != nil {
		return downloadjob.Job{}, false, err
	}
	return l.enqueue(ctx, downloadjob.Job{
		Namespace: ns, Verb: downloadjob.VerbInstall, Variables: vars,
	}, l.deps.PlanInstall)
}

func (l *lifecycle) Update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	ns, err = l.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("update: %w", err)
	}
	return l.enqueue(ctx, downloadjob.Job{
		Namespace: ns, Verb: downloadjob.VerbUpdate, Variables: vars,
	}, l.updater.PlanUpdate)
}

func (l *lifecycle) enqueue(
	ctx context.Context,
	job downloadjob.Job,
	plan planJob,
) (enqueued downloadjob.Job, queued bool, err error) {
	current, found, err := l.unfinished(ctx, job.Namespace)
	if err != nil || found {
		return current, found, err
	}
	target, needed, err := plan(ctx, job.Namespace, job.Variables)
	if err != nil || !needed {
		return downloadjob.Job{}, false, err
	}

	job.ID = uuid.NewString()
	job.Target = target
	job.Holding = l.holding.Folder(job.Namespace)
	job.Stage = downloadjob.StageQueued
	job.QueuedAt = time.Now().UTC()
	err = l.queue.Enqueue(ctx, job)
	if errors.Is(err, apperrors.ErrAlreadyExists) {
		return l.queue.Find(ctx, job.Namespace)
	}
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("%s: %w", job.Verb, err)
	}
	return job, true, nil
}

func (l *lifecycle) unfinished(
	ctx context.Context,
	ns domain.Namespace,
) (downloadjob.Job, bool, error) {
	job, found, err := l.queue.Find(ctx, ns)
	if err != nil || !found || job.Stage != downloadjob.StageInstalling {
		return job, found, err
	}
	rt, err := l.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	ranAlready := rt != nil && rt.LastReturn != nil && rt.LastReturn.JobID == job.ID
	if !ranAlready {
		return job, true, nil
	}
	if err := l.jobs.Concluded(ctx, job.ID); err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("wait for the end of job %s: %w", job.ID, err)
	}
	return l.queue.Find(ctx, ns)
}
