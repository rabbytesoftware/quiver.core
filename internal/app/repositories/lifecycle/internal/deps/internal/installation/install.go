package installation

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (i *installation) CarryOut(
	ctx context.Context,
	job downloadjob.Job,
) error {
	defer i.dropping.HoldLook()()
	plan, err := i.graph.Resolve(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("install: resolve deps: %w", err)
	}
	if err := i.installPlan(ctx, job, plan, i.installOneDep); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	if err := i.installOwn(ctx, job); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	return nil
}

func (i *installation) installOwn(
	ctx context.Context,
	job downloadjob.Job,
) error {
	wanted := order.For(job, job.Namespace, job.Variables)
	refused := i.installAwaited(ctx, wanted, i.open)
	if !isRefusedByParent(refused) {
		return refused
	}
	if err := i.places.Place(ctx, order.For(downloadjob.Job{}, job.Namespace, job.Variables)); err != nil {
		return err
	}
	return i.installAwaited(ctx, wanted, i.open)
}

func (i *installation) installPlan(
	ctx context.Context,
	job downloadjob.Job,
	plan models.Plan,
	install func(
		ctx context.Context,
		job downloadjob.Job,
		ns domain.Namespace,
	) error,
) error {
	identities, err := i.ensurePlan(ctx, plan)
	if err != nil {
		return err
	}
	for _, identity := range identities {
		if err := install(ctx, job, identity); err != nil {
			return err
		}
	}
	return nil
}

func (i *installation) ensurePlan(
	ctx context.Context,
	plan models.Plan,
) ([]domain.Namespace, error) {
	names := make([]domain.Namespace, len(plan))
	for at, entry := range plan {
		names[at] = entry.Namespace
	}
	leave, err := i.entrance.EnterNames("install", names...)
	if err != nil {
		return nil, err
	}
	defer leave()
	identities := make([]domain.Namespace, len(plan))
	for at, name := range names {
		identities[at], err = i.ensureDependency(ctx, name)
		if err != nil {
			return nil, err
		}
	}
	return identities, nil
}

func (i *installation) ensureDependency(
	ctx context.Context,
	declared domain.Namespace,
) (domain.Namespace, error) {
	catalogued, err := order.IsCatalogued(ctx, i.arrow, declared)
	if err != nil {
		return "", err
	}
	if catalogued {
		return declared, nil
	}

	identity, err := i.arrow.AddDependency(ctx, declared)
	if err != nil {
		return "", fmt.Errorf("add dep %s: %w", declared, err)
	}
	return identity, nil
}
