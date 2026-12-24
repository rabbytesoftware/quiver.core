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
	plan, err := i.graph.Resolve(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("install: resolve deps: %w", err)
	}
	if err := i.installPlan(ctx, job, plan); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	if err := i.installAwaited(ctx, order.For(job, job.Namespace, job.Variables)); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	return nil
}

func (i *installation) installPlan(
	ctx context.Context,
	job downloadjob.Job,
	plan models.Plan,
) error {
	identities := make([]domain.Namespace, len(plan))
	for at, entry := range plan {
		identity, err := i.ensureDependency(ctx, entry.Namespace)
		if err != nil {
			return err
		}
		identities[at] = identity
	}
	for _, identity := range identities {
		if err := i.installOneDep(ctx, job, identity); err != nil {
			return err
		}
	}
	return nil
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
