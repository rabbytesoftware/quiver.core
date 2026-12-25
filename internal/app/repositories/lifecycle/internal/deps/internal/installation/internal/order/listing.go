package order

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Listing interface {
	Ordering

	Missing(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domainRuntime.RunOrder, error)
	Needs(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}

type listing struct {
	arrow   Arrow
	runtime Runtime
	graph   Graph
}

func NewListing(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
) Listing {
	return &listing{arrow: arrow, runtime: runtime, graph: graph}
}

func (l *listing) PrepareOrders(
	ctx context.Context,
	job downloadjob.Job,
) ([]domainRuntime.RunOrder, error) {
	plan, err := l.graph.Resolve(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("install: resolve deps: %w", err)
	}
	orders, err := l.OrdersOf(ctx, job, namespacesOf(plan))
	if err != nil {
		return nil, fmt.Errorf("install: %w", err)
	}
	missing, err := stateIs(ctx, l.runtime, job.Namespace, needsFiles)
	if err != nil {
		return nil, fmt.Errorf("install: %w", err)
	}
	if missing {
		orders = append(orders, For(job, job.Namespace, job.Variables))
	}
	return orders, nil
}

func (l *listing) OrdersOf(
	ctx context.Context,
	job downloadjob.Job,
	declared []domain.Namespace,
) ([]domainRuntime.RunOrder, error) {
	return l.ordersOfThose(ctx, job, declared, needsFiles)
}

func (l *listing) Missing(
	ctx context.Context,
	ns domain.Namespace,
) ([]domainRuntime.RunOrder, error) {
	plan, err := l.graph.Resolve(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("resolve deps: %w", err)
	}
	return l.ordersOfThose(ctx, downloadjob.Job{}, namespacesOf(plan), needsInstall)
}

func (l *listing) Needs(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	plan, err := l.graph.Resolve(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("resolve deps: %w", err)
	}
	needs := make([]domain.Namespace, len(plan))
	for i, entry := range plan {
		needs[i], err = Catalogued(ctx, l.arrow, entry.Namespace)
		if err != nil {
			return nil, err
		}
	}
	return needs, nil
}

func (l *listing) ordersOfThose(
	ctx context.Context,
	job downloadjob.Job,
	declared []domain.Namespace,
	wanted func(
		state domain.ArrowState,
	) bool,
) ([]domainRuntime.RunOrder, error) {
	orders := make([]domainRuntime.RunOrder, 0, len(declared))
	for _, ns := range declared {
		found, err := l.orderIf(ctx, job, ns, wanted)
		if err != nil {
			return nil, err
		}
		orders = append(orders, found...)
	}
	return orders, nil
}

func (l *listing) orderIf(
	ctx context.Context,
	job downloadjob.Job,
	declared domain.Namespace,
	wanted func(
		state domain.ArrowState,
	) bool,
) ([]domainRuntime.RunOrder, error) {
	order, err := l.depOrder(ctx, job, declared)
	if err != nil {
		return nil, err
	}
	holds, err := stateIs(ctx, l.runtime, order.Namespace, wanted)
	if err != nil || !holds {
		return nil, err
	}
	return []domainRuntime.RunOrder{order}, nil
}

func (l *listing) depOrder(
	ctx context.Context,
	job downloadjob.Job,
	declared domain.Namespace,
) (domainRuntime.RunOrder, error) {
	order := For(job, declared, nil)
	catalogued, err := IsCatalogued(ctx, l.arrow, declared)
	if err != nil || catalogued {
		return order, err
	}
	manifest, err := l.arrow.ResolveManifest(ctx, declared)
	if err != nil {
		return order, fmt.Errorf("read dep %s: %w", declared, err)
	}
	order.Manifest = manifest
	order.Namespace = manifest.Namespace
	return order, nil
}

func For(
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
