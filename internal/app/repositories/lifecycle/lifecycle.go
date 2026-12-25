package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
<<<<<<< HEAD
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
=======
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/dropping"
>>>>>>> 0bde1c23
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/leftover"
<<<<<<< HEAD
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
=======
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/removal"
>>>>>>> 0bde1c23
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/verb"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Lifecycle interface {
	verb.Switching
	verb.Cancelling
	verb.Leaving
	verb.Working
	verb.Tidying
	entrance.Naming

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
}

type lifecycle struct {
	*ownSwitcher
	*withdrawer
	entrance.Entrance

	arrow    Arrow
	runtime  Runtime
	queue    Queue
<<<<<<< HEAD
	names    hold.Hold
=======
	removal  *removal.Removal
>>>>>>> 0bde1c23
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
	folders Folders,
	ports Ports,
	queue Queue,
	library Library,
	names dropping.Names,
	downloadsRoot string,
<<<<<<< HEAD
	own OwnRow,
) Lifecycle {
	turned := newTurnedRuntime(runtime)
	targets := bracket.NewTargets()
	inFlight := commits.New()
	held := holding.New(downloadsRoot)
	names, needs := hold.New(), hold.NewNeeds()
	entered := entrance.New(names, graph)
	guarded := &enteredRuntime{Runtime: turned, names: names}
	withdrawing := &withdrawer{runtime: runtime, queue: queue, holding: held, needs: needs, inTurn: turned.inTurn}
	targetDeps := deps.NewTargetDeps(arrow, guarded, graph, withdrawing.Withdraw)
	settler := settle.New(arrow, runtime, targets, inFlight, targetDeps, held)
	withdrawing.restore = settler.RestoreInterrupted
	services := service.New(arrow, guarded, graph)
	ends := &updateEnd{settler: settler}
	dependencies := deps.New(arrow, guarded, graph, targets, entered, services, withdrawing.Withdraw, ends.OnUpdateEnded)
	updater := bracket.NewUpdater(arrow, turned, graph, targets, settler, dependencies, services, held, queue, entered)
	switching := retarget.New(
		arrow, turned, folders, ports, dependencies, targetDeps, held, queue, queue, names, needs, entered, settler.Settling,
	)
	ends.switching = switching
=======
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
	updater := bracket.NewUpdater(arrow, turned, graph, targets, settler, dependencies, services, stranding, held, drops, drops)
>>>>>>> 0bde1c23
	performers := map[downloadjob.Verb]jobrunner.Performer{
		downloadjob.VerbInstall: dependencies,
		downloadjob.VerbUpdate:  updater,
		downloadjob.VerbSwitch:  switching,
	}
	left := leftover.New(runtime, dependencies)
<<<<<<< HEAD
	jobs := jobrunner.New(queue, runtime, performers, held, left.Lives, runtime.ResumeRecovery, afterwards)
	withdrawing.abandon, withdrawing.running, withdrawing.letGo = jobs.Abandon, left.Running, switching.LetGo
	enqueuing := &enqueuer{arrow: arrow, queue: queue, holding: held, deps: dependencies, updater: updater}
	ordinary := &switcher{enqueuer: enqueuing, retarget: switching}
	return &lifecycle{
		ownSwitcher: &ownSwitcher{switcher: ordinary, own: own, runtime: runtime, names: names},
		withdrawer:  withdrawing,
		Entrance:    entered,
		arrow:       arrow,
		runtime:     runtime,
		queue:       queue,
		names:       names,
		targets:     targets,
		commits:     inFlight,
		settler:     settler,
		deps:        dependencies,
		updater:     updater,
		advancer:    bracket.NewAdvancer(arrow, runtime, graph, targets),
		jobs:        jobs,
	}
=======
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
>>>>>>> 0bde1c23
}

func (l *lifecycle) enter(
	ctx context.Context,
	op string,
	ns domain.Namespace,
) (row domain.Namespace, leave func(), err error) {
	return l.pass(ctx, op, ns, l.EnterName)
}

func (l *lifecycle) use(
	ctx context.Context,
	op string,
	ns domain.Namespace,
) (row domain.Namespace, leave func(), err error) {
	return l.pass(ctx, op, ns, l.UseName)
}

func (l *lifecycle) pass(
	ctx context.Context,
	op string,
	ns domain.Namespace,
	enter func(
		op string,
		ns domain.Namespace,
	) (leave func(), err error),
) (row domain.Namespace, leave func(), err error) {
	row, err = l.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", op, err)
	}
	leave, err = enter(op, row)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", op, err)
	}
	return row, leave, nil
}

func (l *lifecycle) Install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	row, leave, err := l.enter(ctx, "install", ns)
	if err != nil {
		return downloadjob.Job{}, false, err
	}
	defer leave()
	return l.enqueuer.Install(ctx, row, vars)
}

func (l *lifecycle) Switch(
	ctx context.Context,
	ns domain.Namespace,
	selector string,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	l.runtime.LookForApps(ctx)
	job, queued, err = l.ownSwitcher.Switch(ctx, ns, selector, vars)
	if queued {
		l.jobs.Wake()
	}
	return job, queued, err
}

func (l *lifecycle) RefreshSwitch(
	ctx context.Context,
	ns domain.Namespace,
) (version *domain.Arrow, isSwitching bool, err error) {
	return l.retarget.RefreshVersion(ctx, ns)
}

func (l *lifecycle) CancelJob(
	ctx context.Context,
	id string,
) error {
	if l.jobs.Cancel(id) || l.retarget.Cancel(id) {
		return nil
	}
	return l.withdrawer.CancelJob(ctx, id)
}

func (l *lifecycle) Uninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	row, leave, err := l.enter(ctx, "uninstall", ns)
	if err != nil {
		return err
	}
	defer leave()
	l.runtime.LookForApps(ctx)
	return l.deps.Uninstall(ctx, row, vars)
}

func (l *lifecycle) Remove(
	ctx context.Context,
	ns domain.Namespace,
) error {
	row, leave, err := l.enter(ctx, "remove", ns)
	if err != nil {
		return err
	}
	defer leave()
	return l.deps.Remove(ctx, row)
}

func (l *lifecycle) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	switch method {
	case domain.MethodInstall:
		_, _, err := l.Install(ctx, ns, vars)
		return err
	case domain.MethodUpdate:
		_, _, err := l.Update(ctx, ns, vars)
		return err
	case domain.MethodUninstall:
		return l.Uninstall(ctx, ns, vars)
	case domain.MethodStop:
		return l.Stop(ctx, ns)
	}
	row, leave, err := l.use(ctx, "execute", ns)
	if err != nil {
		return err
	}
	defer leave()
	l.runtime.LookForApps(ctx)
	return l.updater.Execute(ctx, row, method, vars)
}

func (l *lifecycle) Update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (job downloadjob.Job, queued bool, err error) {
	row, leave, err := l.enter(ctx, "update", ns)
	if err != nil {
		return downloadjob.Job{}, false, err
	}
	defer leave()
	l.runtime.LookForApps(ctx)
	return l.enqueuer.Update(ctx, row, vars)
}

func (l *lifecycle) Stop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	row, leave, err := l.use(ctx, "stop", ns)
	if err != nil {
		return err
	}
	defer leave()
	return l.deps.Stop(ctx, row)
}

func (l *lifecycle) Reset(
	ctx context.Context,
	ns domain.Namespace,
) error {
	leave, err := l.EnterName("reset", ns)
	if err != nil {
		return err
	}
	defer leave()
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
	row, leave, err := l.enter(ctx, "update", ns)
	if err != nil {
		return models.UpdateResult{}, err
	}
	defer leave()
	return l.advancer.Recheck(ctx, row)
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
	return l.names.IsTaken(ns) || l.settler.Settling(ns)
}

func (l *lifecycle) HoldBadge(
	ns domain.Namespace,
) bool {
	return l.names.IsTaken(ns) || l.settler.HoldBadge(ns)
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

func (l *lifecycle) RecoverJobs(
	ctx context.Context,
) {
	l.jobs.Recover(ctx)
}

func (l *lifecycle) GoOnWithJobs(
	ctx context.Context,
) {
	l.finishRenames(ctx)
	l.jobs.GoOn()
}

func (l *lifecycle) finishRenames(
	ctx context.Context,
) {
	queue, err := l.queue.Queue(ctx)
	if err != nil {
		slog.WarnContext(ctx, "lifecycle: renames that were cut off wait for the next start", "err", err)
		return
	}
	l.retarget.FinishRenames(ctx, queue.Jobs)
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

func afterwards(
	pause time.Duration,
	then func(),
) {
	time.AfterFunc(pause, then)
}
