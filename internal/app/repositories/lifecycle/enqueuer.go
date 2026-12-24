package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type enqueuer struct {
	arrow   Arrow
	queue   Queue
	open    *openJobs
	holding holding.Holding
	deps    deps.Deps
	updater bracket.Updater
}

func (e *enqueuer) Install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	ns, err = e.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("install: %w", err)
	}
	job, queued, err = e.enqueue(ctx, downloadjob.Job{
		Namespace: ns, Verb: downloadjob.VerbInstall, Variables: vars,
	}, e.deps.PlanInstall)
	if err != nil {
		return downloadjob.Job{}, false, err
	}
	return job, queued, e.deps.MarkWanted(ctx, ns)
}

func (e *enqueuer) Update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	ns, err = e.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("update: %w", err)
	}
	return e.enqueue(ctx, downloadjob.Job{
		Namespace: ns, Verb: downloadjob.VerbUpdate, Variables: vars,
	}, e.updater.PlanUpdate)
}

func (e *enqueuer) enqueue(
	ctx context.Context,
	job downloadjob.Job,
	plan planJob,
) (enqueued downloadjob.Job, queued bool, err error) {
	current, found, err := e.queue.Find(ctx, job.Namespace)
	if err == nil && found && current.Verb != job.Verb {
		current, found, err = e.open.findUnlessOver(ctx, job.Namespace)
	}
	if err != nil || found {
		return current, found, err
	}
	target, needed, err := plan(ctx, job.Namespace, job.Variables)
	if err != nil || !needed {
		return downloadjob.Job{}, false, err
	}

	job.ID = uuid.NewString()
	job.Target = target
	job.Holding = e.holding.Folder(job.Namespace)
	job.Stage = downloadjob.StageQueued
	job.QueuedAt = time.Now().UTC()
	err = e.queue.Enqueue(ctx, job)
	if errors.Is(err, apperrors.ErrAlreadyExists) {
		return e.queue.Find(ctx, job.Namespace)
	}
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("%s: %w", job.Verb, err)
	}
	return job, true, nil
}
