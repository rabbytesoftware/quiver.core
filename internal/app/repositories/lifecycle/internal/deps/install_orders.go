package deps

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/joining"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type installOrders struct {
	arrow   Arrow
	runtime Runtime
	graph   Graph
	joining joining.Joining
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
	missing, err := stateIs(ctx, o.runtime, job.Namespace, needsFiles)
	if err != nil {
		return nil, fmt.Errorf("install: %w", err)
	}
	if missing {
		orders = append(orders, orderFor(job, job.Namespace, job.Variables))
	}
	return orders, nil
}

func (o *installOrders) OrdersOf(
	ctx context.Context,
	job downloadjob.Job,
	declared []domain.Namespace,
) ([]domainRuntime.RunOrder, error) {
	return o.ordersOfThose(ctx, job, declared, needsFiles)
}

func (o *installOrders) ordersOfThose(
	ctx context.Context,
	job downloadjob.Job,
	declared []domain.Namespace,
	wanted func(state domain.ArrowState) bool,
) ([]domainRuntime.RunOrder, error) {
	orders := make([]domainRuntime.RunOrder, 0, len(declared))
	for _, ns := range declared {
		found, err := o.orderIf(ctx, job, ns, wanted)
		if err != nil {
			return nil, err
		}
		orders = append(orders, found...)
	}
	return orders, nil
}

func (o *installOrders) orderIf(
	ctx context.Context,
	job downloadjob.Job,
	declared domain.Namespace,
	wanted func(state domain.ArrowState) bool,
) ([]domainRuntime.RunOrder, error) {
	order, err := o.depOrder(ctx, job, declared)
	if err != nil {
		return nil, err
	}
	holds, err := stateIs(ctx, o.runtime, order.Namespace, wanted)
	if err != nil || !holds {
		return nil, err
	}
	order, err = o.joining.Joined(ctx, declared, order)
	if err != nil {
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
