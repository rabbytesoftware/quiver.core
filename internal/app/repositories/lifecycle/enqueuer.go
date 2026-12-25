package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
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
	job, queued, err = e.open.answering(ctx, ns, downloadjob.VerbInstall)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("install: %w", err)
	}
	if queued {
		return job, true, e.deps.MarkWanted(context.WithoutCancel(ctx), ns)
	}
	return e.enqueue(ctx, downloadjob.Job{
		Namespace: ns, Verb: downloadjob.VerbInstall, Variables: vars,
<<<<<<< HEAD
	}, plan.ToTarget(e.deps.PlanInstall))
=======
	}, e.planWanted)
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
>>>>>>> 0bde1c23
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
<<<<<<< HEAD
=======
	job, queued, err = e.open.answering(ctx, ns, downloadjob.VerbUpdate)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("update: %w", err)
	}
	if queued {
		return job, true, nil
	}
	e.runtime.LookForApps(ctx)
>>>>>>> 0bde1c23
	return e.enqueue(ctx, downloadjob.Job{
		Namespace: ns, Verb: downloadjob.VerbUpdate, Variables: vars,
	}, plan.ToTarget(e.updater.PlanUpdate))
}

func (e *enqueuer) enqueue(
	ctx context.Context,
	job downloadjob.Job,
	planned plan.Plan,
) (enqueued downloadjob.Job, queued bool, err error) {
<<<<<<< HEAD
	current, found, err := e.queue.Find(ctx, job.Namespace)
	if err != nil {
		return downloadjob.Job{}, false, err
	}
	if found {
		return answerWith(current, job)
	}
	done := e.holding.Prepare()
	defer done()
	job.ID = uuid.NewString()
	job.Holding = e.holding.Folder(job.Namespace)
	job, needed, err := planned(ctx, job)
=======
	target, needed, err := plan(ctx, job.Namespace, job.Variables)
>>>>>>> 0bde1c23
	if err != nil || !needed {
		return downloadjob.Job{}, false, err
	}

<<<<<<< HEAD
=======
	ctx = context.WithoutCancel(ctx)
	job.ID = uuid.NewString()
	job.Target = target
	job.Holding = e.holding.Folder(job.Namespace)
>>>>>>> 0bde1c23
	job.Stage = downloadjob.StageQueued
	job.QueuedAt = time.Now().UTC()
	err = e.queue.Enqueue(ctx, job)
	if errors.Is(err, apperrors.ErrAlreadyExists) {
<<<<<<< HEAD
		return e.answerWithTheOther(ctx, job)
=======
		return e.open.answering(ctx, job.Namespace, job.Verb)
>>>>>>> 0bde1c23
	}
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("%s: %w", job.Verb, err)
	}
	return job, true, nil
}

func (e *enqueuer) answerWithTheOther(
	ctx context.Context,
	asked downloadjob.Job,
) (job downloadjob.Job, queued bool, err error) {
	current, found, err := e.queue.Find(ctx, asked.Namespace)
	if err != nil || !found {
		return downloadjob.Job{}, false, errors.Join(err, apperrors.NewStateViolation(string(asked.Verb), "busy with another job"))
	}
	return answerWith(current, asked)
}

func answerWith(
	current downloadjob.Job,
	asked downloadjob.Job,
) (downloadjob.Job, bool, error) {
	isSwitch := current.Verb == downloadjob.VerbSwitch || asked.Verb == downloadjob.VerbSwitch
	isTheSame := current.Verb == asked.Verb && strings.EqualFold(current.SwitchTo.String(), asked.SwitchTo.String())
	if isSwitch && !isTheSame {
		return downloadjob.Job{}, false, apperrors.NewStateViolation(string(asked.Verb), waitingFor(current))
	}
	return current, true, nil
}

func waitingFor(
	job downloadjob.Job,
) string {
	if job.SwitchTo == "" {
		return "waiting for its " + string(job.Verb)
	}
	return "waiting for its switch to " + job.SwitchTo.Ref()
}
