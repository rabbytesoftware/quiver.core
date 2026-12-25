package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/answer"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/plan"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type enqueuer struct {
	arrow   Arrow
	queue   Queue
	answer  *answer.Answer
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
	asked := downloadjob.Job{Namespace: ns, Verb: downloadjob.VerbInstall, Variables: vars}
	job, isThere, err := e.answer.To(ctx, asked)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("install: %w", err)
	}
	if isThere {
		return job, true, e.deps.MarkWanted(context.WithoutCancel(ctx), ns)
	}
	return e.enqueue(ctx, asked, plan.ToTarget(e.planWanted))
}

func (e *enqueuer) planWanted(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (target domain.Available, needed bool, err error) {
	target, needed, err = e.deps.PlanInstall(ctx, ns, vars)
	if err != nil {
		return domain.Available{}, false, err
	}
	return target, needed, e.deps.MarkWanted(context.WithoutCancel(ctx), ns)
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
	asked := downloadjob.Job{Namespace: ns, Verb: downloadjob.VerbUpdate, Variables: vars}
	return e.enqueue(ctx, asked, plan.ToTarget(e.updater.PlanUpdate))
}

func (e *enqueuer) enqueue(
	ctx context.Context,
	job downloadjob.Job,
	planned plan.Plan,
) (enqueued downloadjob.Job, queued bool, err error) {
	current, isThere, err := e.answer.To(ctx, job)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("%s: %w", job.Verb, err)
	}
	if isThere {
		return current, true, nil
	}
	done := e.holding.Prepare()
	defer done()
	job.ID = uuid.NewString()
	job.Holding = e.holding.Folder(job.Namespace)
	job, needed, err := planned(ctx, job)
	if err != nil || !needed {
		return downloadjob.Job{}, false, err
	}
	job.Stage = downloadjob.StageQueued
	job.QueuedAt = time.Now().UTC()
	return e.put(ctx, job)
}

func (e *enqueuer) put(
	ctx context.Context,
	job downloadjob.Job,
) (enqueued downloadjob.Job, queued bool, err error) {
	err = e.queue.Enqueue(context.WithoutCancel(ctx), job)
	if err == nil {
		return job, true, nil
	}
	if !errors.Is(err, apperrors.ErrAlreadyExists) {
		return downloadjob.Job{}, false, fmt.Errorf("%s: %w", job.Verb, err)
	}
	current, isThere, err := e.answer.To(ctx, job)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("%s: %w", job.Verb, err)
	}
	if !isThere {
		return downloadjob.Job{}, false, apperrors.NewStateViolation(string(job.Verb), "busy with another job")
	}
	return current, true, nil
}
