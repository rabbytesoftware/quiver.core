package lifecycle

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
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
	Remove(
		ctx context.Context,
		ns domain.Namespace,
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
	Dependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	RetireLeft(
		ctx context.Context,
	)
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
	withdrawing := &withdrawer{queue: queue, holding: held}
	targetDeps := deps.NewTargetDeps(arrow, runtime, graph, withdrawing.Withdraw)
	settler := settle.New(arrow, runtime, targets, inFlight, targetDeps, held)
	services := service.New(arrow, runtime, graph)
	dependencies := deps.New(arrow, runtime, graph, targets, services, withdrawing.Withdraw, settler.OnUpdateEnded)
	updater := bracket.NewUpdater(arrow, runtime, graph, targets, settler, dependencies, services, held)
	performers := map[downloadjob.Verb]jobrunner.Performer{
		downloadjob.VerbInstall: dependencies,
		downloadjob.VerbUpdate:  updater,
	}
	return &lifecycle{
		enqueuer:   &enqueuer{arrow: arrow, queue: queue, holding: held, deps: dependencies, updater: updater},
		withdrawer: withdrawing,
		runtime:    runtime,
		queue:      queue,
		targets:    targets,
		commits:    inFlight,
		settler:    settler,
		deps:       dependencies,
		updater:    updater,
		advancer:   bracket.NewAdvancer(arrow, runtime, graph, targets),
		jobs:       jobrunner.New(queue, runtime, performers, held),
	}
}

func (l *lifecycle) Uninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	l.runtime.LookForApps(ctx)
	return l.deps.Uninstall(ctx, ns, vars)
}

func (l *lifecycle) Remove(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return l.deps.Remove(ctx, ns)
}

func (l *lifecycle) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	if method != domain.MethodUpdate {
		l.runtime.LookForApps(ctx)
		return l.updater.Execute(ctx, ns, method, vars)
	}
	_, _, err := l.Update(ctx, ns, vars)
	return err
}

func (l *lifecycle) Update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	l.runtime.LookForApps(ctx)
	return l.enqueuer.Update(ctx, ns, vars)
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

func (l *lifecycle) Dependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return l.deps.Dependents(ctx, ns)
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
	return l.commits.Drain(ctx)
}

func (l *lifecycle) RetireLeft(
	ctx context.Context,
) {
	l.settler.RetireLeft(ctx)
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
