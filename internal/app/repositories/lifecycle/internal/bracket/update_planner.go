package bracket

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

const (
	settleGrace = time.Second
	settlePoll  = 10 * time.Millisecond
)

type updatePlanner struct {
	arrow   Arrow
	runtime Runtime
	graph   Graph
	settler Settler
	deps    Deps

<<<<<<< HEAD
	manifests Manifests
	entrance  Entrance
=======
	extensions Extensions
	manifests  Manifests
>>>>>>> 0bde1c23
}

func (p *updatePlanner) PlanUpdate(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (target domain.Available, ahead bool, err error) {
	if err := p.requireUpdatable(ctx, ns); err != nil {
		return domain.Available{}, false, err
	}
	available, err := p.arrow.CheckAvailable(ctx, ns)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("update: %w", err)
	}
	if available == nil {
		return domain.Available{}, false, nil
	}
	job := downloadjob.Job{Namespace: ns, Target: *available, Variables: vars}
	if err := p.refuseHeld(ctx, job); err != nil {
		return domain.Available{}, false, err
	}
	return *available, true, nil
}

func (p *updatePlanner) refuseHeld(
	ctx context.Context,
	job downloadjob.Job,
) error {
	target, err := p.prepared(ctx, job)
	if err != nil {
		return err
	}
	current, err := p.arrow.Get(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("update: get current: %w", err)
	}
	err = p.entrance.RefuseHeld(ctx, "update", p.graph.DiffDeps(current, target.Arrow).Added)
	if errors.Is(err, deptree.ErrCyclicDependency) {
		return fmt.Errorf("%w: %w", apperrors.ErrInvalidManifest, err)
	}
	return err
}

func (p *updatePlanner) prepared(
	ctx context.Context,
	job downloadjob.Job,
) (manifest.Fetched, error) {
	target, err := p.fetchTarget(ctx, job)
	if err != nil {
		return manifest.Fetched{}, err
	}
	if err := p.extensions.RequireNoneStranded(ctx, job.Namespace, target.Arrow); err != nil {
		return manifest.Fetched{}, fmt.Errorf("update: %w", err)
	}
	if err := p.runtime.Prepare(ctx, orderAt(job, target)); err != nil {
		return manifest.Fetched{}, fmt.Errorf("update: %w", err)
	}
	return target, nil
}

func (p *updatePlanner) fetchTarget(
	ctx context.Context,
	job downloadjob.Job,
) (manifest.Fetched, error) {
	known := p.manifests.Target(job.Namespace, job.Target)
	target, err := p.arrow.FetchTarget(ctx, job.Namespace, job.Target, known)
	if err != nil {
		p.rejudge(ctx, job.Namespace)
		return manifest.Fetched{}, fmt.Errorf("update: %w", err)
	}
	return target, nil
}

func (p *updatePlanner) keptTarget(
	ctx context.Context,
	job downloadjob.Job,
) (manifest.Fetched, error) {
	target, err := p.fetchTarget(ctx, job)
	if err != nil {
		return manifest.Fetched{}, err
	}
	if err := p.manifests.KeepTarget(job.Namespace, target); err != nil {
		return manifest.Fetched{}, fmt.Errorf("update: %w", err)
	}
	return target, nil
}

func (p *updatePlanner) PrepareOrders(
	ctx context.Context,
	job downloadjob.Job,
) ([]domainRuntime.RunOrder, error) {
	current, err := p.arrow.Get(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("update: get current: %w", err)
	}
	target, err := p.keptTarget(ctx, job)
	if err != nil {
		return nil, err
	}
<<<<<<< HEAD
	gained := p.graph.DiffDeps(current, target.Arrow).Added
	orders, err := p.deps.OrdersOf(ctx, job, gained)
=======
	orders, err := p.deps.OrdersOf(ctx, job, p.graph.DiffDeps(current, target.Arrow))
>>>>>>> 0bde1c23
	if err != nil {
		return nil, fmt.Errorf("update: %w", err)
	}
	return append(orders, orderAt(job, target)), nil
}

func (p *updatePlanner) Judge(
	ctx context.Context,
	job downloadjob.Job,
) (target domain.Available, moved bool, err error) {
	unmoved, err := p.arrow.TargetUnmoved(ctx, job.Namespace, job.Target)
	if err != nil {
		slog.WarnContext(ctx, "update: is the version still the same, taking the one that was downloaded",
			"ns", job.Namespace, "ref", job.Target.Ref, "err", err)
		return job.Target, false, nil
	}
	if unmoved {
		return job.Target, false, nil
	}
	available, err := p.arrow.CheckAvailable(ctx, job.Namespace)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("update: %w", err)
	}
	if available == nil {
		return domain.Available{}, false, fmt.Errorf("update: %w", apperrors.ErrReleaseMoved)
	}
	return *available, available.Commit != job.Target.Commit, nil
}

func (p *updatePlanner) requireUpdatable(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if !p.awaitSettled(ctx, ns) {
		return fmt.Errorf("update: previous update of %s not settled: %w", ns, apperrors.ErrStateViolation)
	}
	if err := p.requireNothingBeside(ctx, ns); err != nil {
		return fmt.Errorf("update: %w", err)
	}
	state, err := p.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("update: get state: %w", err)
	}
	if !state.CanBegin(domain.MethodUpdate) {
		return fmt.Errorf("update: %w", apperrors.NewStateViolation("update", string(state)))
	}
	return nil
}

func (p *updatePlanner) requireNothingBeside(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := p.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime: %w", err)
	}
	if rt != nil && rt.SideRun != nil {
		return apperrors.NewMethodRunning(rt.SideRun.Method)
	}
	return nil
}

func orderAt(
	job downloadjob.Job,
	target manifest.Fetched,
) domainRuntime.RunOrder {
	order := orderOf(job)
	order.Manifest = target.Arrow
	return order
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

func (p *updatePlanner) rejudge(
	ctx context.Context,
	ns domain.Namespace,
) {
	if _, err := p.arrow.CheckAvailable(ctx, ns); err != nil {
		slog.WarnContext(ctx, "update: judge the target again", "ns", ns, "err", err)
	}
}

func (p *updatePlanner) awaitSettled(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	if !p.settler.Settling(ns) {
		return true
	}
	graceCtx, cancel := context.WithTimeout(ctx, settleGrace)
	defer cancel()

	waiting := true
	for waiting && p.settler.Settling(ns) {
		waiting = tick.Pause(graceCtx, settlePoll)
	}
	return !p.settler.Settling(ns)
}
