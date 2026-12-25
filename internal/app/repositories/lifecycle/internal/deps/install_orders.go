package deps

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

type installOrders struct {
	arrow   Arrow
	runtime Runtime
	plans   kin.Plans
}

func (o *installOrders) PrepareOrders(
	ctx context.Context,
	job downloadjob.Job,
) ([]domainRuntime.RunOrder, error) {
	plan, err := o.plans.Resolve(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("install: resolve deps: %w", err)
	}
	orders, err := o.ordersOfThose(ctx, job, namespacesOf(plan), needsFiles)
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
	diff models.DepDiff,
) ([]domainRuntime.RunOrder, error) {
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
	if err := o.requireNoExtension(ctx, order); err != nil {
		return nil, err
	}
	return []domainRuntime.RunOrder{order}, nil
}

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
