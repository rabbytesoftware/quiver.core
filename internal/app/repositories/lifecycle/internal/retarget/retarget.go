package retarget

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/grip"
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
	grip      grip.Grip
	stepping  stepping.Stepping
	names     grip.Names
	jobs      Jobs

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
	jobs Jobs,
	names grip.Names,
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
		grip:      grip.New(names),
		stepping:  stepping.New(),
		names:     names,
		jobs:      jobs,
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
	if err := r.grip.Take(ctx, job); err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	defer r.grip.Release(job.ID)
	other, isWaiting, err := r.jobs.Find(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	if isWaiting {
		return fmt.Errorf("switch: %w", apperrors.NewStateViolation("switch", "waiting for its "+string(other.Verb)))
	}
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
	doing, leave := r.enter(ctx, job)
	defer leave()
	err := r.grip.Take(doing, job)
	if err != nil && !isCancelled(doing) {
		return fmt.Errorf("switch: %w", err)
	}
	if err == nil {
		err = r.run(doing, job)
	}
	leave()
	if err == nil {
		return nil
	}
	if isCancelled(doing) {
		return r.cancelled(ctx, job)
	}
	if ctx.Err() == nil {
		r.letGo(ctx, job, job.Namespace)
	}
	return fmt.Errorf("switch: %w", err)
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
		r.recordFailure(ctx, job, err)
		r.takeBack(ctx, job)
	}
	return err
}

func (r *retarget) recordFailure(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) {
	if err := r.jobs.RecordFailure(ctx, job.ID, reason); err != nil {
		slog.WarnContext(ctx, "switch: write down why it failed", "ns", job.Namespace, "reason", reason, "err", err)
	}
}

func (r *retarget) runWith(
	ctx context.Context,
	job downloadjob.Job,
	target manifest.Fetched,
	added []domain.Namespace,
) error {
	drop := r.needs.Add(added)
	defer drop()
	if err := r.noteAdded(ctx, job.Namespace, added); err != nil {
		return err
	}
	if err := r.deps.InstallAdded(ctx, job, added); err != nil {
		return err
	}
	if err := r.runtime.SettlePorts(ctx, job.Namespace); err != nil {
		return fmt.Errorf("close the ports: %w", err)
	}
	r.markBegun(job.ID)
	return r.deps.RunAwaited(ctx, orderAt(job, target.Arrow), r.runtime.BeginUpdate)
}

func (r *retarget) noteAdded(
	ctx context.Context,
	ns domain.Namespace,
	added []domain.Namespace,
) error {
	if len(added) == 0 {
		return nil
	}
	rt, err := r.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	pending := rt.PendingDeps()
	pending.AddedDeps = slices.Concat(pending.AddedDeps, added)
	if err := r.runtime.SettleDepSync(ctx, ns, pending); err != nil {
		return fmt.Errorf("note what the new version adds: %w", err)
	}
	return nil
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

func (r *retarget) Hold(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return r.grip.Take(ctx, job)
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
