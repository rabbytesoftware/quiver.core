package order

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/kin"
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
}

type listing struct {
	arrow   Arrow
	runtime Runtime
	plans   kin.Plans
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
<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order/listing.go
	plan, err := l.graph.Resolve(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("install: resolve deps: %w", err)
	}
	orders, err := l.OrdersOf(ctx, job, namespacesOf(plan))
=======
	plan, err := o.plans.Resolve(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("install: resolve deps: %w", err)
	}
	orders, err := o.ordersOfThose(ctx, job, namespacesOf(plan), needsFiles)
>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/internal/deps/install_orders.go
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
	diff models.DepDiff,
) ([]domainRuntime.RunOrder, error) {
<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order/listing.go
	return l.ordersOfThose(ctx, job, declared, needsFiles)
=======
	gained, err := o.gainedBy(ctx, diff)
	if err != nil {
		return nil, err
	}
	return o.ordersOfThose(ctx, job, gained, needsFiles)
}

func (o *installOrders) gainedBy(
	ctx context.Context,
	diff models.DepDiff,
) (gained []domain.Namespace, err error) {
	for _, edge := range diff.Added {
		gained = append(gained, edge.Identity())
	}
	for _, changed := range diff.Constrained {
		isMet, err := o.isMet(ctx, changed.After())
		if err != nil {
			return nil, err
		}
		if isMet {
			continue
		}
		gained = append(gained, changed.After())
	}
	return gained, nil
}

func (o *installOrders) isMet(
	ctx context.Context,
	declared domain.Namespace,
) (bool, error) {
	if declared.Ref() != "" {
		return false, nil
	}
	_, err := o.arrow.ResolveCatalogued(ctx, declared)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/internal/deps/install_orders.go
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
	if err := o.requireNoExtension(ctx, order); err != nil {
		return nil, err
	}
	return []domainRuntime.RunOrder{order}, nil
}

<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order/listing.go
func (l *listing) depOrder(
=======
func (o *installOrders) requireNoExtension(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	missing, err := stateIs(ctx, o.runtime, order.Namespace, needsFiles)
	if err != nil || !missing {
		return err
	}
	arrow, err := o.manifestOf(ctx, order)
	if err != nil {
		return err
	}
	if arrow.Extends == nil {
		return nil
	}
	return apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{arrow.Extends.Arrow})
}

func (o *installOrders) manifestOf(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (*domain.Arrow, error) {
	if order.Manifest != nil {
		return order.Manifest, nil
	}
	row, err := o.arrow.Get(ctx, order.Namespace)
	if err != nil {
		return nil, fmt.Errorf("read dep %s: %w", order.Namespace, err)
	}
	return row, nil
}

func (o *installOrders) depOrder(
>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/internal/deps/install_orders.go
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
