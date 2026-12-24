package retarget

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/stepping"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Retarget interface {
	Plan(
		ctx context.Context,
		job downloadjob.Job,
	) (planned downloadjob.Job, isInstalled bool, err error)
	Rename(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Orders(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domainRuntime.RunOrder, error)
	Judge(
		ctx context.Context,
		job downloadjob.Job,
	) (target domain.Available, moved bool, err error)
	Retired(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domain.Namespace, error)
	CarryOut(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Hold(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Record(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Restore(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Refresh(
		ctx context.Context,
		job downloadjob.Job,
	) error
	RefreshVersion(
		ctx context.Context,
		ns domain.Namespace,
	) (version *domain.Arrow, isSwitching bool, err error)
	Cancel(
		jobID string,
	) (isCancelled bool)
	FinishRenames(
		ctx context.Context,
		jobs []downloadjob.Job,
	)
	TakeEnd(
		run domainRuntime.ArrowRuntime,
	) (isOwn bool)
}

type retarget struct {
	arrow     Arrow
	runtime   Runtime
	deps      Deps
	needs     Needs
	admission *admission
	moving    moving.Moving
	targets   *targets
	grip      *grip
	stepping  stepping.Stepping
	names     Names

	mu    sync.Mutex
	begun map[string]bool
}

func New(
	arrow Arrow,
	runtime Runtime,
	folders Folders,
	ports Ports,
	deps Deps,
	targetDeps TargetDeps,
	manifests Manifests,
	names Names,
	needs Needs,
	settling func(
		ns domain.Namespace,
	) bool,
) Retarget {
	targets := &targets{arrow: arrow, manifests: manifests}
	return &retarget{
		arrow:     arrow,
		runtime:   runtime,
		deps:      deps,
		needs:     needs,
		admission: &admission{arrow: arrow, runtime: runtime, deps: deps, targetDeps: targetDeps, settling: settling},
		moving:    moving.New(arrow, runtime, folders, ports, targetDeps),
		targets:   targets,
		grip:      newGrip(names),
		stepping:  stepping.New(),
		names:     names,
		begun:     map[string]bool{},
	}
}

func (r *retarget) Plan(
	ctx context.Context,
	job downloadjob.Job,
) (planned downloadjob.Job, isInstalled bool, err error) {
	target, err := r.targets.newest(ctx, job)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	job.SwitchTo = target.Arrow.Namespace
	job.Target = target.Release
	plan, err := r.admission.admit(ctx, job, target)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	job.Retired = plan.retired
	job.Needed, err = r.deps.HasInstalledDependent(ctx, job.Namespace)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: who needs %s: %w", job.Namespace, err)
	}
	return job, plan.isInstalled, nil
}

func (r *retarget) Rename(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if err := r.grip.take(ctx, job); err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	defer r.grip.release(job.ID)
	target, err := r.targets.of(ctx, job)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	plan, err := r.admission.admit(ctx, job, target)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	if plan.isInstalled {
		return fmt.Errorf("switch: %w", apperrors.NewStateViolation("switch", "installed"))
	}
	if err := r.moving.Rename(ctx, job.Namespace, job.SwitchTo, releaseOf(target)); err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	return nil
}

func (r *retarget) Orders(
	ctx context.Context,
	job downloadjob.Job,
) ([]domainRuntime.RunOrder, error) {
	target, added, _, err := r.compare(ctx, job)
	if err != nil {
		return nil, err
	}
	orders, err := r.deps.OrdersOf(ctx, job, added)
	if err != nil {
		return nil, fmt.Errorf("switch: %w", err)
	}
	return append(orders, orderAt(job, target.Arrow)), nil
}

func (r *retarget) compare(
	ctx context.Context,
	job downloadjob.Job,
) (target manifest.Fetched, added, retired []domain.Namespace, err error) {
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return manifest.Fetched{}, nil, nil, fmt.Errorf("switch: get runtime of %s: %w", job.Namespace, err)
	}
	target, err = r.targets.of(ctx, job)
	if err != nil {
		return manifest.Fetched{}, nil, nil, fmt.Errorf("switch: %w", err)
	}
	added, retired, err = r.admission.compare(ctx, job.Namespace, rt, target.Arrow)
	if err != nil {
		return manifest.Fetched{}, nil, nil, fmt.Errorf("switch: %w", err)
	}
	return target, added, retired, nil
}

func (r *retarget) Judge(
	ctx context.Context,
	job downloadjob.Job,
) (target domain.Available, moved bool, err error) {
	newest, err := r.targets.newest(ctx, job)
	if err != nil {
		slog.WarnContext(ctx, "switch: is the version still the same, taking the one that was downloaded",
			"ns", job.SwitchTo, "ref", job.Target.Ref, "err", err)
		return job.Target, false, nil
	}
	return newest.Release, newest.Release.Commit != job.Target.Commit, nil
}

func (r *retarget) Retired(
	ctx context.Context,
	job downloadjob.Job,
) ([]domain.Namespace, error) {
	_, _, retired, err := r.compare(ctx, job)
	return retired, err
}

func (r *retarget) Refresh(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if _, err := r.targets.again(ctx, job); err != nil {
		return fmt.Errorf("switch: read the version again: %w", err)
	}
	return nil
}

func (r *retarget) RefreshVersion(
	ctx context.Context,
	ns domain.Namespace,
) (version *domain.Arrow, isSwitching bool, err error) {
	job, isSwitching := r.stepping.Of(ns)
	if !isSwitching {
		return nil, false, nil
	}
	target, err := r.targets.again(ctx, job)
	if err != nil {
		return nil, true, fmt.Errorf("switch: read the version again: %w", err)
	}
	return target.Arrow, true, nil
}

func (r *retarget) Cancel(
	jobID string,
) (isCancelled bool) {
	return r.stepping.Cancel(jobID)
}

func (r *retarget) FinishRenames(
	ctx context.Context,
	jobs []downloadjob.Job,
) {
	r.moving.FinishRenames(ctx, func(
		ctx context.Context,
		names ...domain.Namespace,
	) (letGo func(), err error) {
		if areOfAJob(jobs, names) {
			return nil, apperrors.NewStateViolation("switch", "moved by its job")
		}
		return r.names.Take(ctx, names...)
	})
}

func areOfAJob(
	jobs []downloadjob.Job,
	names []domain.Namespace,
) bool {
	isTheirs := func(name domain.Namespace) bool { return slices.Contains(names, name) }
	return slices.ContainsFunc(jobs, func(job downloadjob.Job) bool {
		return !job.Stage.Finished() && slices.ContainsFunc(job.Names(), isTheirs)
	})
}

func (r *retarget) CarryOut(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if err := r.grip.take(ctx, job); err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	err := r.runCancellable(ctx, job)
	if err == nil {
		return r.Record(ctx, job)
	}
	if errors.Is(err, downloadjob.ErrCancelled) {
		return r.cancelled(ctx, job)
	}
	if ctx.Err() == nil {
		r.letGo(ctx, job, job.Namespace)
	}
	return fmt.Errorf("switch: %w", err)
}

func (r *retarget) runCancellable(
	ctx context.Context,
	job downloadjob.Job,
) error {
	doing, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	r.stepping.Enter(job, stop)
	defer r.stepping.Leave(job.ID)
	err := r.run(doing, job)
	if err != nil && errors.Is(context.Cause(doing), downloadjob.ErrCancelled) {
		return downloadjob.ErrCancelled
	}
	return err
}

func (r *retarget) cancelled(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if err := r.runtime.EndRuns(ctx, job.ID); err != nil {
		return fmt.Errorf("switch: %w: %w", downloadjob.ErrCancelled, err)
	}
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("switch: %w: read how it ended: %w", downloadjob.ErrCancelled, err)
	}
	if hasEndedWell(rt, job.ID) {
		return r.Record(ctx, job)
	}
	return errors.Join(fmt.Errorf("switch: %w", downloadjob.ErrCancelled), r.Restore(ctx, job))
}

func hasEndedWell(
	rt *domainRuntime.ArrowRuntime,
	jobID string,
) bool {
	return rt != nil && rt.LastReturn.Succeeded() && rt.LastReturn.JobID == jobID
}

func (r *retarget) run(
	ctx context.Context,
	job downloadjob.Job,
) error {
	r.runtime.LookForApps(ctx)
	target, err := r.targets.of(ctx, job)
	if err != nil {
		return err
	}
	plan, err := r.admission.admit(ctx, job, target)
	if err != nil {
		return err
	}
	if !plan.isInstalled {
		return apperrors.NewStateViolation("switch", string(domain.ArrowStateAbsent))
	}
	err = r.runWith(ctx, job, target, plan.added)
	if err != nil && ctx.Err() == nil {
		r.takeBack(ctx, job, plan.added)
	}
	return err
}

func (r *retarget) runWith(
	ctx context.Context,
	job downloadjob.Job,
	target manifest.Fetched,
	added []domain.Namespace,
) error {
	drop := r.needs.Add(added)
	defer drop()
	if err := r.deps.InstallAdded(ctx, job, added); err != nil {
		return err
	}
	if err := r.runtime.SettlePorts(ctx, job.Namespace); err != nil {
		return fmt.Errorf("close the ports: %w", err)
	}
	r.markBegun(job.ID)
	return r.deps.RunAwaited(ctx, orderAt(job, target.Arrow), r.runtime.BeginUpdate)
}

func (r *retarget) markBegun(
	jobID string,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.begun[jobID] = true
}

func (r *retarget) TakeEnd(
	run domainRuntime.ArrowRuntime,
) (isOwn bool) {
	if run.LastReturn == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	isOwn = r.begun[run.LastReturn.JobID]
	delete(r.begun, run.LastReturn.JobID)
	return isOwn
}

func (r *retarget) takeBack(
	ctx context.Context,
	job downloadjob.Job,
	added []domain.Namespace,
) {
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err == nil {
		err = r.moving.TakeAway(ctx, job.Namespace, added, rt.PendingDeps())
	}
	if err != nil {
		slog.WarnContext(ctx, "switch: take away what was installed only for it", "ns", job.Namespace, "added", added, "err", err)
	}
}

func (r *retarget) Hold(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return r.grip.take(ctx, job)
}

func (r *retarget) Record(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if err := r.grip.take(ctx, job); err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	err := r.move(ctx, job)
	if _, isAbandoned := errors.AsType[*moving.AbandonedError](err); isAbandoned {
		return errors.Join(fmt.Errorf("switch: %w", err), r.Restore(ctx, job))
	}
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	r.letGo(ctx, job, job.SwitchTo)
	if err := r.arrow.RecordUsage(ctx, job.SwitchTo); err != nil {
		slog.WarnContext(ctx, "switch: measure the folder", "ns", job.SwitchTo, "err", err)
	}
	return nil
}

func (r *retarget) move(
	ctx context.Context,
	job downloadjob.Job,
) error {
	target, err := r.targets.of(ctx, job)
	if err != nil {
		return moving.GiveUpOn(fmt.Errorf("read the version %s goes to: %w", job.Namespace, err))
	}
	return r.moving.GoOn(ctx, job, releaseOf(target))
}

func (r *retarget) letGo(
	ctx context.Context,
	job downloadjob.Job,
	ns domain.Namespace,
) {
	r.grip.release(job.ID)
	if err := r.runtime.ReconcileVersionBadge(ctx, ns); err != nil {
		slog.WarnContext(ctx, "switch: reconcile the badge", "ns", ns, "err", err)
	}
	if job.Needed {
		r.deps.TakeUnneeded(ctx, ns)
	}
}

func (r *retarget) Restore(
	ctx context.Context,
	job downloadjob.Job,
) error {
	_, added, _, err := r.compare(ctx, job)
	if err != nil {
		slog.WarnContext(ctx, "switch: what was installed only for it can't be told, it stays", "ns", job.Namespace, "err", err)
	}
	if len(added) > 0 {
		r.takeBack(ctx, job, added)
	}
	r.letGo(ctx, job, job.Namespace)
	return nil
}

func releaseOf(
	target manifest.Fetched,
) models.Release {
	return models.Release{
		SelectorKind: target.Arrow.SelectorKind,
		Target:       target.Release,
		Manifest:     target.Raw,
		Filename:     target.Filename,
	}
}
