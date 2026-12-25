package bracket

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const restoreTimeout = 30 * time.Second

type Updater interface {
	Execute(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	PlanUpdate(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (target domain.Available, ahead bool, err error)
	PrepareOrders(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domainRuntime.RunOrder, error)
	Judge(
		ctx context.Context,
		job downloadjob.Job,
	) (target domain.Available, moved bool, err error)
	CarryOut(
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
	HasArrived(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error)
	Reset(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type updater struct {
	*updatePlanner

	targets  Targets
	services Services
<<<<<<< HEAD
	failures Failures
=======
	drops    Drops
	look     Look
>>>>>>> 0bde1c23
}

func NewUpdater(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	targets Targets,
	settler Settler,
	deps Deps,
	services Services,
	extensions Extensions,
	manifests Manifests,
<<<<<<< HEAD
	failures Failures,
	entrance Entrance,
) Updater {
	return &updater{
		updatePlanner: &updatePlanner{
			arrow: arrow, runtime: runtime, graph: graph, settler: settler, deps: deps, manifests: manifests, entrance: entrance,
		},
		targets:  targets,
		services: services,
		failures: failures,
=======
	drops Drops,
	look Look,
) Updater {
	return &updater{
		updatePlanner: &updatePlanner{
			arrow: arrow, runtime: runtime, graph: graph, settler: settler, deps: deps,
			extensions: extensions, manifests: manifests,
		},
		targets:  targets,
		services: services,
		drops:    drops,
		look:     look,
>>>>>>> 0bde1c23
	}
}

func (u *updater) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	ns, err := u.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return fmt.Errorf("execute: %w", err)
	}
	if method == domain.MethodExecute {
		return u.services.RunWithServices(ctx, ns, vars)
	}
	return u.runtime.BeginExecution(ctx, ns, method, vars)
}

func (u *updater) Reset(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := u.runtime.Settle(ctx, ns); err != nil {
		return fmt.Errorf("reset: %w", err)
	}
	if err := u.requireNothingBeside(ctx, ns); err != nil {
		return fmt.Errorf("reset: %w", err)
	}
	if err := u.runtime.RequireEnded(ctx, ns); err != nil {
		return fmt.Errorf("reset: %w", err)
	}
	if err := u.runtime.Forget(ctx, ns); err != nil {
		return fmt.Errorf("reset: %w", err)
	}
	u.targets.Take(ns)
	u.services.StopUnneeded(ctx)
	return nil
}

func (u *updater) CarryOut(
	ctx context.Context,
	job downloadjob.Job,
) error {
	defer u.look.HoldLook()()
	settled, stop := u.settler.Outcome(job.Namespace)
	defer stop()
	leave, err := u.begin(ctx, job)
	if err != nil {
		return err
	}
	defer leave()
	select {
	case outcome := <-settled:
		return outcome
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (u *updater) Record(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return u.settler.Record(ctx, job.Namespace, job.Target)
}

func (u *updater) Restore(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return u.settler.RestoreInterrupted(ctx, job.Namespace)
}

func (u *updater) HasArrived(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error) {
	row, err := u.arrow.Get(ctx, job.Namespace)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("update: which version %s is at: %w", job.Namespace, err)
	}
	at := domain.Available{Ref: row.Resolved.Ref, Commit: row.Resolved.Commit}
	return at.Commit != "" && at == job.Target, nil
}

func (u *updater) begin(
	ctx context.Context,
	job downloadjob.Job,
) (leave func(), err error) {
	closeBracket, err := u.targets.Open(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("update: %w", err)
	}
	defer closeBracket()
	u.runtime.LookForApps(ctx)
	if err := u.requireUpdatable(ctx, job.Namespace); err != nil {
		return nil, err
	}
	current, err := u.arrow.Get(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("update: get current: %w", err)
	}
	target, err := u.prepared(ctx, job)
	if err != nil {
		return nil, err
	}
<<<<<<< HEAD
	leave, err = u.entrance.EnterNeeds("update", current, target.Arrow)
	if err != nil {
		return nil, fmt.Errorf("update: %w", err)
	}
	if err := u.change(ctx, job, current, target); err != nil {
		leave()
		return nil, err
	}
	return leave, nil
}

func (u *updater) change(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
	target manifest.Fetched,
) error {
	if err := u.keepInstalled(ctx, job.Namespace); err != nil {
		return err
=======
	if err := u.keepInstalled(ctx, current, target); err != nil {
		return fmt.Errorf("update: %w", err)
>>>>>>> 0bde1c23
	}
	began, err := u.stopAndBegin(ctx, job, current, target)
	if err != nil && !began {
		u.recordFailure(ctx, job, err)
		u.settler.RestoreAbandoned(ctx, job.Namespace)
	}
	return err
}

func (u *updater) recordFailure(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) {
	if ctx.Err() != nil {
		return
	}
	if err := u.failures.RecordFailure(ctx, job.ID, reason); err != nil {
		slog.WarnContext(ctx, "update: write down why it failed", "ns", job.Namespace, "reason", reason, "err", err)
	}
}

func (u *updater) keepInstalled(
	ctx context.Context,
	current *domain.Arrow,
	target manifest.Fetched,
) error {
	installed, err := u.arrow.InstalledManifest(ctx, current.Namespace)
	if err != nil {
		return fmt.Errorf("read what is installed: %w", err)
	}
	installed.Needs, err = u.look.MeantBy(ctx, *current)
	if err != nil {
		return fmt.Errorf("what is needed so far: %w", err)
	}
	installed.Aside, err = u.look.VersionsOf(ctx, u.graph.DiffDeps(current, target.Arrow).Gained())
	if err != nil {
		return fmt.Errorf("which versions make way: %w", err)
	}
	if err := u.manifests.KeepInstalled(current.Namespace, installed); err != nil {
		return fmt.Errorf("keep what is installed: %w", err)
	}
	return nil
}

func (u *updater) stopAndBegin(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
	target manifest.Fetched,
) (began bool, err error) {
	if err := u.deps.StopIfRunning(ctx, job.Namespace); err != nil {
		return false, fmt.Errorf("update: stop: %w", err)
	}
	if err := u.runtime.SettlePorts(ctx, job.Namespace); err != nil {
		return false, fmt.Errorf("update: close the ports: %w", err)
	}
	return u.stageAndBegin(ctx, job, current, target)
}

func (u *updater) stageAndBegin(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
	target manifest.Fetched,
) (began bool, err error) {
	staged, err := u.stage(ctx, job.Namespace, current, target)
	if err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	if err := u.deps.SyncTargetDeps(ctx, job, current, staged); err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	if err := u.drops.Return(ctx, *staged); err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	undo := u.targets.Put(job.Namespace, job.Target)
	err = u.runtime.BeginUpdate(ctx, orderOf(job))
	if err == nil {
		return true, nil
	}
	if ctx.Err() != nil && u.updateBegan(ctx, job.Namespace) {
		return true, err
	}
	undo()
	return false, err
}

func (u *updater) updateBegan(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	if !u.targets.Pending(ns) {
		return true
	}
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
	defer cancel()
	state, err := u.runtime.GetState(readCtx, ns)
	return err == nil && state == domain.ArrowStateUpdating
}
