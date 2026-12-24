package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type installPlanner struct {
	*installOrders

	family Family
}

func (p *installPlanner) MarkWanted(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := p.requireCatalogued(ctx, ns); err != nil {
		return err
	}
	if err := p.arrow.MarkUserInstalled(ctx, ns); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	return nil
}

func (p *installPlanner) requireCatalogued(
	ctx context.Context,
	ns domain.Namespace,
) error {
	exists, err := p.arrow.Exists(ctx, ns)
	if err != nil {
		return fmt.Errorf("install: %w", err)
	}
	if !exists {
		return fmt.Errorf("install: %w", apperrors.ErrNotFound)
	}
	return nil
}

func (p *installPlanner) PlanInstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (target domain.Available, needed bool, err error) {
	if err := p.requireCatalogued(ctx, ns); err != nil {
		return domain.Available{}, false, err
	}
	needed, err = p.freshNeedsInstall(ctx, ns)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	if !needed {
		return p.planMissing(ctx, ns)
	}
	if err := p.settle(ctx, ns, vars); err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	target, err = p.recordedTarget(context.WithoutCancel(ctx), ns)
	return target, err == nil, err
}

func (p *installPlanner) settle(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	extended, err := extendedBy(ctx, p.arrow, ns)
	if err != nil {
		return err
	}
	waits, err := stateIs(ctx, p.runtime, ns, needsFiles)
	if err != nil {
		return err
	}
	if extended != "" && waits {
		return p.place(ctx, ns, vars)
	}
	if _, err := p.endedPlan(ctx, ns); err != nil {
		return err
	}
	if err := p.runtime.Prepare(ctx, orderFor(downloadjob.Job{}, ns, vars)); err != nil {
		return err
	}
	if extended != "" {
		return nil
	}
	return p.family.Joining.Leave(context.WithoutCancel(ctx), ns)
}

func (p *installPlanner) endedPlan(
	ctx context.Context,
	ns domain.Namespace,
) (models.Plan, error) {
	plan, err := p.plans.Resolve(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("resolve deps: %w", err)
	}
	for _, need := range plan {
		if err := p.requireEnded(ctx, need.Namespace); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

func (p *installPlanner) requireEnded(
	ctx context.Context,
	declared domain.Namespace,
) error {
	needed, err := p.cataloguedOr(ctx, declared)
	if err != nil {
		return err
	}
	return p.runtime.RequireEnded(ctx, needed)
}

func (p *installPlanner) freshNeedsInstall(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	needed, err := stateNeedsInstall(ctx, p.runtime, ns)
	if err != nil || !needed {
		return false, err
	}
	extended, err := extendedBy(ctx, p.arrow, ns)
	if err != nil || extended != "" {
		return err == nil, err
	}
	if err := p.advanceToAvailable(ctx, ns); err != nil {
		return false, err
	}
	return stateNeedsInstall(ctx, p.runtime, ns)
}

func (p *installPlanner) planMissing(
	ctx context.Context,
	ns domain.Namespace,
) (target domain.Available, needed bool, err error) {
	plan, err := p.endedPlan(ctx, ns)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	missing, err := p.ordersOfThose(ctx, downloadjob.Job{}, namespacesOf(plan), needsInstall)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	if len(missing) == 0 {
		return domain.Available{}, false, nil
	}
	target, err = p.recordedTarget(ctx, ns)
	return target, err == nil, err
}

func (p *installPlanner) recordedTarget(
	ctx context.Context,
	ns domain.Namespace,
) (domain.Available, error) {
	row, err := p.arrow.Get(ctx, ns)
	if err != nil {
		return domain.Available{}, fmt.Errorf("install: get row: %w", err)
	}
	return domain.Available{Ref: row.Resolved.RefOr(ns.Ref()), Commit: row.Resolved.Commit}, nil
}

func (p *installPlanner) advanceToAvailable(
	ctx context.Context,
	ns domain.Namespace,
) error {
	closeBracket, err := p.family.Brackets.Open(ctx, ns)
	if err != nil {
		return err
	}
	defer closeBracket()
	state, err := p.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state == domain.ArrowStateInstalling || !needsInstall(state) {
		return nil
	}
	row, err := p.arrow.Get(ctx, ns)
	if err != nil {
		return fmt.Errorf("get row: %w", err)
	}
	if row.Available == nil {
		return nil
	}
	target, err := p.arrow.CheckAvailable(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "install: re-check the release ahead, acting on the recorded one",
			"ns", ns, "ahead", row.Available.Ref, "err", err)
		target = row.Available
	}
	if target == nil {
		return nil
	}

	err = p.arrow.Advance(ctx, ns, *target, nil)
	if err == nil {
		return nil
	}
	if !errors.Is(err, apperrors.ErrNotFound) && !errors.Is(err, apperrors.ErrFetchFailed) {
		return fmt.Errorf("advance to %s: %w", target.Ref, err)
	}
	slog.WarnContext(ctx, "install: the release ahead cannot be read, installing the recorded one",
		"ns", ns, "ahead", target.Ref, "err", err)
	return nil
}

func (p *installPlanner) Judge(
	ctx context.Context,
	job downloadjob.Job,
) (target domain.Available, moved bool, err error) {
	needed, err := stateNeedsInstall(ctx, p.runtime, job.Namespace)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	if !needed || job.Target.Commit == "" {
		return job.Target, false, nil
	}
	if err := p.recheck(ctx, job); err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	target, err = p.recordedTarget(ctx, job.Namespace)
	return target, target.Commit != job.Target.Commit, err
}

func (p *installPlanner) recheck(
	ctx context.Context,
	job downloadjob.Job,
) error {
	extended, err := extendedBy(ctx, p.arrow, job.Namespace)
	if err != nil {
		return err
	}
	unmoved := p.isUnmoved(ctx, job)
	if !unmoved {
		_, err = p.arrow.CheckAvailable(ctx, job.Namespace)
	}
	if err != nil {
		return err
	}
	if extended != "" {
		return p.place(ctx, job.Namespace, job.Variables)
	}
	if unmoved {
		return nil
	}
	return p.advanceToAvailable(ctx, job.Namespace)
}

func (p *installPlanner) isUnmoved(
	ctx context.Context,
	job downloadjob.Job,
) bool {
	unmoved, err := p.arrow.TargetUnmoved(ctx, job.Namespace, job.Target)
	if err != nil {
		slog.WarnContext(ctx, "install: is the version still the same, installing the recorded one",
			"ns", job.Namespace, "ref", job.Target.Ref, "err", err)
		return true
	}
	return unmoved
}

func (p *installPlanner) Refresh(
	ctx context.Context,
	job downloadjob.Job,
) error {
	orders, err := p.PrepareOrders(ctx, job)
	if err != nil {
		return err
	}
	for _, order := range orders {
		if err := p.refreshRow(ctx, order); err != nil {
			return fmt.Errorf("install: %w", err)
		}
	}
	return nil
}

func (p *installPlanner) refreshRow(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if order.Manifest != nil {
		return nil
	}
	target, err := p.recordedTarget(ctx, order.Namespace)
	if err != nil || target.Commit == "" {
		return err
	}
	_, err = p.arrow.RefreshToTarget(ctx, order.Namespace, target)
	return err
}
