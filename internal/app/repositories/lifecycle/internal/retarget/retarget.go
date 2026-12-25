package retarget

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/claim"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/grip"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/stepping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/version"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Retarget interface {
	Planning
	Performing
	Concluding
	Holding
	Steering
}

type retarget struct {
	arrow     Arrow
	runtime   Runtime
	deps      Deps
	needing   Dependents
	drops     Drops
	claim     claim.Claim
	admission admission.Admission
	moving    moving.Moving
	versions  version.Reader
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
	folders moving.Folders,
	ports moving.Ports,
	links moving.Links,
	deps Deps,
	needing Dependents,
	extensions admission.Extensions,
	drops Drops,
	look stepping.Look,
	manifests version.Manifests,
	jobs Jobs,
	names grip.Names,
	needs claim.Needs,
	entrance claim.Entrance,
	settling func(
		ns domain.Namespace,
	) bool,
) Retarget {
	return &retarget{
		arrow:     arrow,
		runtime:   runtime,
		deps:      deps,
		needing:   needing,
		drops:     drops,
		claim:     claim.New(entrance, needs),
		admission: admission.New(arrow, runtime, needing, extensions, deps, settling),
		moving:    moving.New(arrow, runtime, folders, ports, links),
		versions:  version.NewReader(arrow, manifests),
		grip:      grip.New(names),
		stepping:  stepping.New(look),
		names:     names,
		jobs:      jobs,
		begun:     map[string]bool{},
	}
}

func (r *retarget) Plan(
	ctx context.Context,
	job downloadjob.Job,
) (planned downloadjob.Job, isInstalled bool, err error) {
	target, err := r.versions.Newest(ctx, job)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	job.SwitchTo = target.Arrow.Namespace
	job.Target = target.Release
	plan, err := r.admission.Admit(ctx, job, target)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	if err := r.claim.RefuseHeld(ctx, job.SwitchTo, plan.Added); err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: %w", err)
	}
	job.Retired = plan.Retired
	job.Needed, err = r.needing.HasInstalledDependent(ctx, job.Namespace)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("switch: who needs %s: %w", job.Namespace, err)
	}
	return job, plan.IsInstalled, nil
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
	target, err := r.versions.Of(ctx, job)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	plan, err := r.admission.Admit(ctx, job, target)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	if plan.IsInstalled {
		return fmt.Errorf("switch: %w", apperrors.NewStateViolation("switch", "installed"))
	}
	leave, err := r.claim.EnterRow(target.Arrow)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	defer leave()
	if err := r.moving.Rename(ctx, job.Namespace, job.SwitchTo, releaseOf(target)); err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	return nil
}

func (r *retarget) PrepareOrders(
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
	return append(orders, admission.OrderOf(job, target.Arrow)), nil
}

func (r *retarget) compare(
	ctx context.Context,
	job downloadjob.Job,
) (target manifest.Fetched, added, retired []domain.Namespace, err error) {
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return manifest.Fetched{}, nil, nil, fmt.Errorf("switch: get runtime of %s: %w", job.Namespace, err)
	}
	target, err = r.versions.Of(ctx, job)
	if err != nil {
		return manifest.Fetched{}, nil, nil, fmt.Errorf("switch: %w", err)
	}
	added, retired, err = r.admission.Compare(ctx, job.Namespace, rt, target.Arrow)
	if err != nil {
		return manifest.Fetched{}, nil, nil, fmt.Errorf("switch: %w", err)
	}
	return target, added, retired, nil
}

func (r *retarget) Judge(
	ctx context.Context,
	job downloadjob.Job,
) (target domain.Available, moved bool, err error) {
	newest, err := r.versions.Newest(ctx, job)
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
	if _, err := r.versions.Again(ctx, job); err != nil {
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
	target, err := r.versions.Again(ctx, job)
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
	target, err := r.versions.Of(ctx, job)
	if err != nil {
		return err
	}
	plan, err := r.admission.Admit(ctx, job, target)
	if err != nil {
		return err
	}
	if !plan.IsInstalled {
		return apperrors.NewStateViolation("switch", string(domain.ArrowStateAbsent))
	}
	err = r.runWith(ctx, job, target, plan.Added)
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
	leave, err := r.claim.EnterSteps(target.Arrow, added)
	if err != nil {
		return err
	}
	defer leave()
	if err := r.noteAdded(ctx, job.Namespace, added); err != nil {
		return err
	}
	if err := r.drops.MakeWay(ctx, job, *target.Arrow, added); err != nil {
		return err
	}
	if err := r.deps.InstallAdded(ctx, job, added); err != nil {
		return err
	}
	if err := r.drops.Return(ctx, *target.Arrow); err != nil {
		return err
	}
	if err := r.runtime.SettlePorts(ctx, job.Namespace); err != nil {
		return fmt.Errorf("close the ports: %w", err)
	}
	r.markBegun(job.ID)
	return r.deps.RunAwaited(ctx, admission.OrderOf(job, target.Arrow), r.runtime.BeginUpdate)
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
	if err := r.grip.Take(ctx, job); err != nil {
		return err
	}
	if job.WaitingFor != "" {
		r.grip.Lend(job)
	}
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
