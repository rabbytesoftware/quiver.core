package installation

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

func (i *installation) InstallSynced(
	ctx context.Context,
	job downloadjob.Job,
	added []domain.Namespace,
) error {
	if len(added) == 0 {
		return nil
	}
	identities, err := i.ensureAddedDeps(ctx, job.Namespace, added)
	if err != nil {
		return err
	}
	_, err = i.graph.Resolve(ctx, job.Namespace)
	if errors.Is(err, deptree.ErrCyclicDependency) {
		return fmt.Errorf("sync deps: %w: %w", apperrors.ErrInvalidManifest, err)
	}
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	for _, name := range added {
		if err := i.installWithOwnDeps(ctx, job, identities[name]); err != nil {
			return fmt.Errorf("sync deps: %w", err)
		}
	}
	return nil
}

func (i *installation) installWithOwnDeps(
	ctx context.Context,
	job downloadjob.Job,
	ns domain.Namespace,
) error {
	if err := i.AwaitLeaving(ctx, ns); err != nil {
		return err
	}
	needed, err := order.NeedsInstall(ctx, i.runtime, ns)
	if err != nil {
		return fmt.Errorf("%s: %w", ns, err)
	}
	if !needed {
		return nil
	}
	plan, err := i.graph.Resolve(ctx, ns)
	if err != nil {
		return fmt.Errorf("resolve deps of %s: %w", ns, err)
	}
	if err := i.installPlan(ctx, job, plan, i.bring); err != nil {
		return err
	}
	return i.bring(ctx, job, ns)
}

func (i *installation) bring(
	ctx context.Context,
	job downloadjob.Job,
	ns domain.Namespace,
) error {
	if err := i.AwaitLeaving(ctx, ns); err != nil {
		return err
	}
	isNew, err := order.NeedsInstall(ctx, i.runtime, ns)
	if err != nil {
		return fmt.Errorf("%s: %w", ns, err)
	}
	if !isNew {
		return i.installOneDep(ctx, job, ns)
	}
	row, err := order.Catalogued(ctx, i.arrow, ns)
	if err != nil {
		return err
	}
	if err := i.dropping.MarkBrought(ctx, row); err != nil {
		return err
	}
	return i.installOneDep(ctx, job, ns)
}

func (i *installation) ensureAddedDeps(
	ctx context.Context,
	ns domain.Namespace,
	added []domain.Namespace,
) (map[domain.Namespace]domain.Namespace, error) {
	identities := make(map[domain.Namespace]domain.Namespace, len(added))
	for _, name := range added {
		identity, err := i.ensureDependency(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("sync deps: %w", err)
		}
		if identity == ns {
			return nil, fmt.Errorf("sync deps: %s depends on itself: %w", ns, apperrors.ErrInvalidManifest)
		}
		identities[name] = identity
	}
	return identities, nil
}
