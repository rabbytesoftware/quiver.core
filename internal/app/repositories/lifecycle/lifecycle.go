package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/removal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/rowremoval"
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
	names    hold.Hold
	keeping  *keeping.Keeping
	rows     rowremoval.RowRemoval
	removal  *removal.Removal
	targets  bracket.Targets
	commits  commits.Commits
	settler  settle.Settler
	deps     deps.Deps
	updater  bracket.Updater
	advancer bracket.Advancer
	jobs     jobrunner.JobRunner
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
	return l.rows.Remove(ctx, row)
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
	return l.keeping.Dependents(ctx, ns)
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
