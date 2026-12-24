package bracket

import (
	"context"
	"fmt"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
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
	Orders(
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
	Reset(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type updater struct {
	*updatePlanner

	arrow   Arrow
	runtime Runtime
	targets Targets
	settler Settler
	deps    Deps
}

func NewUpdater(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	targets Targets,
	settler Settler,
	deps Deps,
) Updater {
	return &updater{
		updatePlanner: &updatePlanner{arrow: arrow, runtime: runtime, graph: graph, settler: settler, deps: deps},
		arrow:         arrow,
		runtime:       runtime,
		targets:       targets,
		settler:       settler,
		deps:          deps,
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
	return u.runtime.BeginExecution(ctx, ns, method, vars)
}

func (u *updater) Reset(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := u.runtime.Forget(ctx, ns); err != nil {
		return fmt.Errorf("reset: %w", err)
	}
	u.targets.Take(ns)
	return nil
}

func (u *updater) CarryOut(
	ctx context.Context,
	job downloadjob.Job,
) error {
	settled, stop := u.settler.Outcome(job.Namespace)
	defer stop()
	if err := u.begin(ctx, job); err != nil {
		return err
	}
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

func (u *updater) begin(
	ctx context.Context,
	job downloadjob.Job,
) error {
	closeBracket, err := u.targets.Open(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	defer closeBracket()
	if err := u.requireSettled(ctx, job.Namespace); err != nil {
		return err
	}

	state, err := u.runtime.GetState(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("update: get state: %w", err)
	}
	if !state.CanBegin(domain.MethodUpdate) {
		return fmt.Errorf("update: %w", apperrors.NewStateViolation("update", string(state)))
	}
	current, err := u.arrow.Get(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("update: get current: %w", err)
	}

	if err := u.deps.StopIfRunning(ctx, job.Namespace); err != nil {
		return fmt.Errorf("update: stop: %w", err)
	}
	return u.stageAndBegin(ctx, job, current)
}

func (u *updater) stageAndBegin(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
) error {
	target, err := u.arrow.RefreshToTarget(ctx, job.Namespace, job.Target)
	if err != nil {
		u.rejudge(ctx, job.Namespace)
		return fmt.Errorf("update: %w", err)
	}
	began, err := u.beginStaged(ctx, job, current, target)
	if err != nil && !began {
		u.settler.RestoreAbandoned(ctx, job.Namespace)
	}
	return err
}

func (u *updater) beginStaged(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
	target *domain.Arrow,
) (began bool, err error) {
	if err := u.deps.SyncTargetDeps(ctx, job, current, target); err != nil {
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
