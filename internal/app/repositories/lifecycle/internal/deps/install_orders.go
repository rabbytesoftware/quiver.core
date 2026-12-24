package deps

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type installOrders struct {
	arrow   Arrow
	runtime Runtime
	graph   Graph
}

func (o *installOrders) Orders(
	ctx context.Context,
	job downloadjob.Job,
) ([]domainRuntime.RunOrder, error) {
	plan, err := o.graph.Resolve(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("install: resolve deps: %w", err)
	}
	orders, err := o.OrdersOf(ctx, job, namespacesOf(plan))
	if err != nil {
		return nil, fmt.Errorf("install: %w", err)
	}
	needed, err := stateNeedsInstall(ctx, o.runtime, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("install: %w", err)
	}
	if needed {
		orders = append(orders, orderFor(job, job.Namespace, job.Variables))
	}
	return orders, nil
}

func (o *installOrders) OrdersOf(
	ctx context.Context,
	job downloadjob.Job,
	declared []domain.Namespace,
) ([]domainRuntime.RunOrder, error) {
	orders := make([]domainRuntime.RunOrder, 0, len(declared))
	for _, ns := range declared {
		missing, err := o.missingOrders(ctx, job, ns)
		if err != nil {
			return nil, err
		}
		orders = append(orders, missing...)
	}
	return orders, nil
}

func (o *installOrders) missingOrders(
	ctx context.Context,
	job downloadjob.Job,
	declared domain.Namespace,
) ([]domainRuntime.RunOrder, error) {
	order, err := o.depOrder(ctx, job, declared)
	if err != nil {
		return nil, err
	}
	needed, err := stateNeedsInstall(ctx, o.runtime, order.Namespace)
	if err != nil || !needed {
		return nil, err
	}
	return []domainRuntime.RunOrder{order}, nil
}

func (o *installOrders) depOrder(
	ctx context.Context,
	job downloadjob.Job,
	declared domain.Namespace,
) (domainRuntime.RunOrder, error) {
	order := orderFor(job, declared, nil)
	catalogued, err := isCatalogued(ctx, o.arrow, declared)
	if err != nil || catalogued {
		return order, err
	}
	manifest, err := o.arrow.ResolveManifest(ctx, declared)
	if err != nil {
		return order, fmt.Errorf("read dep %s: %w", declared, err)
	}
	order.Manifest = manifest
	order.Namespace = manifest.Namespace
	return order, nil
}

func orderFor(
	job downloadjob.Job,
	ns domain.Namespace,
	vars map[string]string,
) domainRuntime.RunOrder {
	return domainRuntime.RunOrder{
		Namespace: ns,
		Method:    domain.MethodInstall,
		Variables: vars,
		JobID:     job.ID,
		Holding:   job.Holding,
	}
}

func namespacesOf(
	plan models.Plan,
) []domain.Namespace {
	namespaces := make([]domain.Namespace, 0, len(plan))
	for _, entry := range plan {
		namespaces = append(namespaces, entry.Namespace)
	}
	return namespaces
}
