package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/removal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Lifecycle interface {
	Install(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (job downloadjob.Job, queued bool, err error)
	Update(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (job downloadjob.Job, queued bool, err error)
	Withdraw(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Uninstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	Execute(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	Stop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Reset(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Recheck(
		ctx context.Context,
		ns domain.Namespace,
	) (models.UpdateResult, error)
	Settling(
		ns domain.Namespace,
	) bool
	HoldBadge(
		ns domain.Namespace,
	) bool
	UpdateTarget(
		ns domain.Namespace,
	) (domain.Available, bool)
	Drain(
		ctx context.Context,
	) error
	Start() error
	StartJobs(
		ctx context.Context,
	)
	StopJobs(
		ctx context.Context,
	) error
	ChangeParent(
		ctx context.Context,
		ns domain.Namespace,
		change func(
			ctx context.Context,
		) error,
	) error
	Methods(
		ctx context.Context,
		arrow domain.Arrow,
	) ([]domain.MethodEntry, error)
	StopUnneededServices(
		ctx context.Context,
	)
}

type lifecycle struct {
	*enqueuer
	*withdrawer

	runtime  Runtime
	queue    Queue
	removal  removal.Removal
	turns    parentturn.ParentTurn
	targets  bracket.Targets
	commits  commits.Commits
	settler  settle.Settler
	deps     deps.Deps
	updater  bracket.Updater
	advancer bracket.Advancer
	jobs     jobrunner.JobRunner
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	queue Queue,
	downloadsRoot string,
) Lifecycle {
	targets := bracket.NewTargets()
	inFlight := commits.New()
	held := holding.New(downloadsRoot)
	settler := settle.New(arrow, runtime, targets, inFlight, held)
	withdrawing := &withdrawer{queue: queue, holding: held}
	services := service.New(arrow, runtime, graph)
	turns := parentturn.New(arrow)
	accepting := admission.New(arrow, runtime, graph, domain.CurrentOS())
	leaving := removal.New(runtime, graph, turns, withdrawing.Withdraw, withdrawing.requireNotInstalling)
	dependencies := deps.New(arrow, runtime, graph, services, deps.Family{
		Brackets: targets,
		Choosing: accepting,
		Joining:  accepting,
		Keeping:  keeping.New(arrow, runtime, graph, withdrawing.hasJob),
		Removal:  leaving,
		Turns:    turns,
	}, withdrawing.Withdraw, settler.OnUpdateEnded)
	stranding := admission.NewStranding(arrow, runtime, graph, domain.CurrentOS())
	updater := bracket.NewUpdater(arrow, runtime, graph, targets, settler, dependencies, services, stranding, turns, held)
	performers := map[downloadjob.Verb]jobrunner.Performer{
		downloadjob.VerbInstall: dependencies,
		downloadjob.VerbUpdate:  updater,
	}
	jobs := jobrunner.New(queue, runtime, performers, held)
	open := &openJobs{queue: queue, runtime: runtime, jobs: jobs}
	return &lifecycle{
		enqueuer:   &enqueuer{arrow: arrow, queue: queue, open: open, holding: held, deps: dependencies, updater: updater},
		withdrawer: withdrawing,
		runtime:    runtime,
		queue:      queue,
		removal:    leaving,
		turns:      turns,
		targets:    targets,
		commits:    inFlight,
		settler:    settler,
		deps:       dependencies,
		updater:    updater,
		advancer:   bracket.NewAdvancer(arrow, runtime, graph, targets),
		jobs:       jobs,
	}
}

func (l *lifecycle) Uninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	return l.deps.Uninstall(ctx, ns, vars)
}

func (l *lifecycle) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	if method != domain.MethodUpdate {
		return l.updater.Execute(ctx, ns, method, vars)
	}
	_, _, err := l.Update(ctx, ns, vars)
	return err
}

func (l *lifecycle) Stop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return l.deps.Stop(ctx, ns)
}

func (l *lifecycle) Reset(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := l.updater.Reset(ctx, ns); err != nil {
		return err
	}
	l.jobs.Abandon(ns)
	return nil
}

func (l *lifecycle) Recheck(
	ctx context.Context,
	ns domain.Namespace,
) (models.UpdateResult, error) {
	return l.advancer.Recheck(ctx, ns)
}

func (l *lifecycle) Settling(
	ns domain.Namespace,
) bool {
	return l.settler.Settling(ns)
}

func (l *lifecycle) HoldBadge(
	ns domain.Namespace,
) bool {
	return l.settler.HoldBadge(ns)
}

func (l *lifecycle) UpdateTarget(
	ns domain.Namespace,
) (domain.Available, bool) {
	return l.targets.Peek(ns)
}

func (l *lifecycle) Drain(
	ctx context.Context,
) error {
	return errors.Join(l.removal.Drain(ctx), l.commits.Drain(ctx))
}

func (l *lifecycle) ChangeParent(
	ctx context.Context,
	ns domain.Namespace,
	change func(
		ctx context.Context,
	) error,
) error {
	done, err := l.turns.TakeFamily(ctx, ns)
	if err != nil {
		return err
	}
	defer done()
	return change(ctx)
}

func (l *lifecycle) Methods(
	ctx context.Context,
	arrow domain.Arrow,
) ([]domain.MethodEntry, error) {
	return l.deps.Methods(ctx, arrow)
}

func (l *lifecycle) StopUnneededServices(
	ctx context.Context,
) {
	l.deps.StopUnneeded(ctx)
}

func (l *lifecycle) Start() error {
	if err := l.runtime.OnRuntimeEnded(l.deps.OnRuntimeEnded); err != nil {
		return fmt.Errorf("lifecycle: subscribe runtime ended: %w", err)
	}
	wake := func(context.Context, downloadjob.Queue) { l.jobs.Wake() }
	if err := l.queue.OnChanged(wake); err != nil {
		return fmt.Errorf("lifecycle: subscribe queue changed: %w", err)
	}
	return nil
}

func (l *lifecycle) StartJobs(
	ctx context.Context,
) {
	l.jobs.Start(ctx)
}

func (l *lifecycle) StopJobs(
	ctx context.Context,
) error {
	return l.jobs.Stop(ctx)
}
