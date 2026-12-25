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
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/dropping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/leftover"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/removal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
	CancelJob(
		ctx context.Context,
		id string,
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
		adopted domain.Namespace,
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
	OnEndedLate(
		ctx context.Context,
	)
	OnTakenAway(
		ctx context.Context,
		ns domain.Namespace,
	) error
	ForgetInstalled(
		ctx context.Context,
		ns domain.Namespace,
	)
}

type lifecycle struct {
	*enqueuer
	*withdrawer

	runtime  Runtime
	queue    Queue
	removal  *removal.Removal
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
	library Library,
	names dropping.Names,
	downloadsRoot string,
) (repository Lifecycle, isFree IsFreeFn) {
	turned := &turnedRuntime{Runtime: runtime}
	targets := bracket.NewTargets()
	inFlight := commits.New()
	held := holding.New(downloadsRoot)
	withdrawing := &withdrawer{runtime: runtime, queue: queue, holding: held, whileNothingBegins: turned.whileNothingBegins}
	services := service.New(arrow, runtime, graph)
	turns := parentturn.New(arrow, graph)
	accepting := admission.New(arrow, runtime, graph, turns, domain.CurrentOS())
	leaving := removal.New(runtime, runtime, runtime, graph, turns, withdrawing.Withdraw, withdrawing.requireNotInstalling)
	keeps := keeping.New(keeping.Sources{
		Marker: arrow, States: runtime, Kinship: graph, Library: library, HasJob: withdrawing.hasJob,
	}, domain.CurrentOS())
	drops := dropping.New(dropping.Sources{
		Library: library, Rows: arrow, Runtime: runtime, Names: names, Keeping: keeps, Removal: leaving, Queue: queue, Manifests: held,
	}, domain.CurrentOS())
	settler := settle.New(arrow, runtime, targets, inFlight, held, drops)
	withdrawing.restore = settler.RestoreInterrupted
	dependencies := deps.New(arrow, turned, services, deps.Family{
		Plans:    graph,
		Needs:    graph,
		Brackets: targets,
		Choosing: accepting,
		Joining:  accepting,
		Keeping:  keeps,
		Removal:  leaving,
		Leaving:  runtime,
		Dropping: drops,
	}, settler.OnUpdateEnded)
	stranding := admission.NewStranding(arrow, runtime, graph, domain.CurrentOS())
	updater := bracket.NewUpdater(arrow, turned, graph, targets, settler, dependencies, services, stranding, held, drops, drops, drops)
	performers := map[downloadjob.Verb]jobrunner.Performer{
		downloadjob.VerbInstall: dependencies,
		downloadjob.VerbUpdate:  updater,
	}
	left := leftover.New(runtime, dependencies)
	settleRows := func(ctx context.Context) (hasSettled bool, err error) {
		hasSettled, err = runtime.ResumeRecovery(ctx)
		return hasSettled, errors.Join(err, drops.Look(ctx))
	}
	jobs := jobrunner.New(queue, runtime, performers, held, turns, left.Lives, settleRows)
	withdrawing.abandon, withdrawing.running = jobs.Abandon, left.Running
	drops.OnArmed(jobs.Wake)
	turns.OnChange(drops.Rearm)
	turns.DroppedBy(drops.DroppedBy)
	open := &openJobs{queue: queue, runtime: runtime}
	return &lifecycle{
		enqueuer: &enqueuer{
			arrow: arrow, runtime: runtime, queue: queue, open: open, holding: held, deps: dependencies, updater: updater,
		},
		withdrawer: withdrawing,
		runtime:    runtime,
		queue:      queue,
		removal:    leaving,
		targets:    targets,
		commits:    inFlight,
		settler:    settler,
		deps:       dependencies,
		updater:    updater,
		advancer:   bracket.NewAdvancer(arrow, runtime, graph, targets),
		jobs:       jobs,
	}, turns.IsFree
}

func (l *lifecycle) Uninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	l.runtime.LookForApps(ctx)
	return l.deps.Uninstall(ctx, ns, vars)
}

func (l *lifecycle) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	if method == domain.MethodUpdate {
		_, _, err := l.Update(ctx, ns, vars)
		return err
	}
	l.runtime.LookForApps(ctx)
	return l.updater.Execute(ctx, ns, method, vars)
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

func (l *lifecycle) OnEndedLate(
	ctx context.Context,
) {
	l.jobs.Wake()
	l.StopUnneededServices(ctx)
}

func (l *lifecycle) OnTakenAway(
	ctx context.Context,
	ns domain.Namespace,
) error {
	l.ForgetInstalled(ctx, ns)
	return l.deps.RetireNeedsOf(ctx, ns)
}

func (l *lifecycle) Start() error {
	if err := l.runtime.OnRuntimeEnded(l.onRuntimeEnded); err != nil {
		return fmt.Errorf("lifecycle: subscribe runtime ended: %w", err)
	}
	wake := func(context.Context, downloadjob.Queue) { l.jobs.Wake() }
	if err := l.queue.OnChanged(wake); err != nil {
		return fmt.Errorf("lifecycle: subscribe queue changed: %w", err)
	}
	return nil
}

func (l *lifecycle) onRuntimeEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if isUninstalled(rt) {
		l.ForgetInstalled(ctx, rt.Ref)
	}
	l.deps.OnRuntimeEnded(ctx, rt)
}

func isUninstalled(
	rt domainRuntime.ArrowRuntime,
) bool {
	return rt.LastReturn != nil && rt.LastReturn.Method == domain.MethodUninstall && rt.LastReturn.Succeeded()
}

func (l *lifecycle) StartJobs(
	ctx context.Context,
	adopted domain.Namespace,
) {
	l.settler.Adopted(adopted)
	l.jobs.Start(ctx)
}

func (l *lifecycle) StopJobs(
	ctx context.Context,
) error {
	return l.jobs.Stop(ctx)
}
