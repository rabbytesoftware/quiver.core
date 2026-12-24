package deps

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) Orders(
	ctx context.Context,
	job downloadjob.Job,
) ([]domainRuntime.RunOrder, error) {
	plan, err := d.graph.Resolve(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("install: resolve deps: %w", err)
	}
	orders, err := d.OrdersOf(ctx, job, namespacesOf(plan))
	if err != nil {
		return nil, fmt.Errorf("install: %w", err)
	}
	needed, err := d.stateNeedsInstall(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("install: %w", err)
	}
	if needed {
		orders = append(orders, orderFor(job, job.Namespace, job.Variables))
	}
	return orders, nil
}

func (d *deps) OrdersOf(
	ctx context.Context,
	job downloadjob.Job,
	declared []domain.Namespace,
) ([]domainRuntime.RunOrder, error) {
	var orders []domainRuntime.RunOrder
	for _, ns := range declared {
		missing, err := d.missingOrders(ctx, job, ns)
		if err != nil {
			return nil, err
		}
		orders = append(orders, missing...)
	}
	return orders, nil
}

func (d *deps) missingOrders(
	ctx context.Context,
	job downloadjob.Job,
	declared domain.Namespace,
) ([]domainRuntime.RunOrder, error) {
	order, err := d.depOrder(ctx, job, declared)
	if err != nil {
		return nil, err
	}
	needed, err := d.stateNeedsInstall(ctx, order.Namespace)
	if err != nil || !needed {
		return nil, err
	}
	return []domainRuntime.RunOrder{order}, nil
}

func (d *deps) depOrder(
	ctx context.Context,
	job downloadjob.Job,
	declared domain.Namespace,
) (domainRuntime.RunOrder, error) {
	order := orderFor(job, declared, nil)
	catalogued, err := d.isCatalogued(ctx, declared)
	if err != nil || catalogued {
		return order, err
	}
	manifest, err := d.arrow.ResolveManifest(ctx, declared)
	if err != nil {
		return order, fmt.Errorf("read dep %s: %w", declared, err)
	}
	order.Manifest = manifest
	order.Namespace = manifest.Namespace
	return order, nil
}

func (d *deps) Judge(
	ctx context.Context,
	job downloadjob.Job,
) (target domain.Available, moved bool, err error) {
	needed, err := d.stateNeedsInstall(ctx, job.Namespace)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	if !needed || job.Target.Commit == "" {
		return job.Target, false, nil
	}
	if err := d.follow(ctx, job); err != nil {
		return domain.Available{}, false, fmt.Errorf("install: %w", err)
	}
	target, err = d.recordedTarget(ctx, job.Namespace)
	return target, target.Commit != job.Target.Commit, err
}

func (d *deps) follow(
	ctx context.Context,
	job downloadjob.Job,
) error {
	unmoved, err := d.arrow.TargetUnmoved(ctx, job.Namespace, job.Target)
	if err != nil {
		slog.WarnContext(ctx, "install: is the version still the same, installing the recorded one",
			"ns", job.Namespace, "ref", job.Target.Ref, "err", err)
		return nil
	}
	if unmoved {
		return nil
	}
	if _, err := d.arrow.CheckAvailable(ctx, job.Namespace); err != nil {
		return err
	}
	return d.advanceToAvailable(ctx, job.Namespace)
}

func (d *deps) Refresh(
	ctx context.Context,
	job downloadjob.Job,
) error {
	orders, err := d.Orders(ctx, job)
	if err != nil {
		return err
	}
	for _, order := range orders {
		if err := d.refreshRow(ctx, order); err != nil {
			return fmt.Errorf("install: %w", err)
		}
	}
	return nil
}

func (d *deps) refreshRow(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if order.Manifest != nil {
		return nil
	}
	target, err := d.recordedTarget(ctx, order.Namespace)
	if err != nil || target.Commit == "" {
		return err
	}
	_, err = d.arrow.RefreshToTarget(ctx, order.Namespace, target)
	return err
}
