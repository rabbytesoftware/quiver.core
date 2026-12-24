package bracket

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

// restoreTimeout bounds reading a row back after its caller gave up, which
// must happen even then.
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
	Refresh(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Begin(
		ctx context.Context,
		job downloadjob.Job,
	) error
	CarryOut(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Reset(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type updater struct {
	arrow   Arrow
	runtime Runtime
	graph   Graph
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
		arrow:   arrow,
		runtime: runtime,
		graph:   graph,
		targets: targets,
		settler: settler,
		deps:    deps,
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
	if err := u.Begin(ctx, job); err != nil {
		return err
	}
	select {
	case outcome := <-settled:
		return outcome
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (u *updater) Begin(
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
	if !updatable(state) {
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

func updatable(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateReady || state == domain.ArrowStateOutdated || state == domain.ArrowStateRunning
}

func (u *updater) requireSettled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if u.awaitSettled(ctx, ns) {
		return nil
	}
	return fmt.Errorf("update: previous update of %s not settled: %w", ns, apperrors.ErrStateViolation)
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

func orderOf(
	job downloadjob.Job,
) domainRuntime.RunOrder {
	return domainRuntime.RunOrder{
		Namespace: job.Namespace,
		Method:    domain.MethodUpdate,
		Variables: job.Variables,
		TargetRef: job.Target.Ref,
		JobID:     job.ID,
		Holding:   job.Holding,
	}
}

// rejudge checks ns again after its target could not be staged: a target the
// fetch found empty is recorded so, and stops being offered.
func (u *updater) rejudge(
	ctx context.Context,
	ns domain.Namespace,
) {
	if _, err := u.arrow.CheckAvailable(ctx, ns); err != nil {
		slog.WarnContext(ctx, "update: judge the target again", "ns", ns, "err", err)
	}
}

// updateBegan reports, after the caller gave up during BeginUpdate, whether
// the update was accepted anyway: the runtime reads updating, or the run
// already ended and its end took the remembered target. A run that began owns
// the outcome, and its end settles the row.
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

const (
	settleGrace = time.Second
	settlePoll  = 10 * time.Millisecond
)

func (u *updater) awaitSettled(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	if !u.settler.Settling(ns) {
		return true
	}
	graceCtx, cancel := context.WithTimeout(ctx, settleGrace)
	defer cancel()
	tick := time.NewTicker(settlePoll)
	defer tick.Stop()

	waiting := true
	for waiting && u.settler.Settling(ns) {
		waiting = awaitTick(graceCtx, tick.C)
	}
	return !u.settler.Settling(ns)
}

func awaitTick(
	ctx context.Context,
	tick <-chan time.Time,
) bool {
	select {
	case <-ctx.Done():
		return false
	case <-tick:
		return true
	}
}
