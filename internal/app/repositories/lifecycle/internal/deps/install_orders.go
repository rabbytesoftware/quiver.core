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
		order, needed, err := d.missingOrder(ctx, job, ns)
		if err != nil {
			return nil, err
		}
		if needed {
			orders = append(orders, order)
		}
	}
	return orders, nil
}

func (d *deps) missingOrder(
	ctx context.Context,
	job downloadjob.Job,
	declared domain.Namespace,
) (order domainRuntime.RunOrder, needed bool, err error) {
	order = orderFor(job, declared, nil)
	catalogued, err := d.isCatalogued(ctx, declared)
	if err != nil {
		return order, false, err
	}
	if !catalogued {
		order.Manifest, err = d.arrow.ResolveManifest(ctx, declared)
	}
	if err != nil {
		return order, false, fmt.Errorf("read dep %s: %w", declared, err)
	}
	if !catalogued {
		order.Namespace = order.Manifest.Namespace
	}
	needed, err = d.stateNeedsInstall(ctx, order.Namespace)
	return order, needed, err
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
