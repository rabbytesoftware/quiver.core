package installation

import (
	"context"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (i *installation) InstallAdded(
	ctx context.Context,
	job downloadjob.Job,
	added []domain.Namespace,
) error {
	identities, err := i.ensureAddedDeps(ctx, job.Namespace, added)
	if err != nil {
		return err
	}
	for _, name := range added {
		if err := i.refuseCycle(ctx, job, identities[name]); err != nil {
			return err
		}
	}
	for _, name := range added {
		if err := i.installWithOwnDeps(ctx, job, identities[name]); err != nil {
			return err
		}
	}
	return nil
}

func (i *installation) refuseCycle(
	ctx context.Context,
	job downloadjob.Job,
	dependency domain.Namespace,
) error {
	plan, err := i.graph.Resolve(ctx, dependency)
	if err != nil {
		return fmt.Errorf("resolve deps of %s: %w", dependency, err)
	}
	needsTheArrow := func(entry models.PlanEntry) bool {
		return entry.Namespace.Names(job.Namespace) || entry.Namespace.Names(job.SwitchTo)
	}
	if slices.ContainsFunc(plan, needsTheArrow) {
		return fmt.Errorf("%s needs the arrow that needs it: %w", dependency, apperrors.ErrInvalidManifest)
	}
	return nil
}
