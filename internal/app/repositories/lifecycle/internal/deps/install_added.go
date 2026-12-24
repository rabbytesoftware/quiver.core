package deps

import (
	"context"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (d *deps) InstallAdded(
	ctx context.Context,
	job downloadjob.Job,
	added []domain.Namespace,
) error {
	identities, err := d.ensureAddedDeps(ctx, job.Namespace, added)
	if err != nil {
		return err
	}
	for _, name := range added {
		if err := d.refuseCycle(ctx, job, identities[name]); err != nil {
			return err
		}
	}
	for _, name := range added {
		if err := d.installWithOwnDeps(ctx, job, identities[name]); err != nil {
			return err
		}
	}
	return nil
}

func (d *deps) refuseCycle(
	ctx context.Context,
	job downloadjob.Job,
	dependency domain.Namespace,
) error {
	plan, err := d.graph.Resolve(ctx, dependency)
	if err != nil {
		return fmt.Errorf("resolve deps of %s: %w", dependency, err)
	}
	needsTheArrow := func(entry models.PlanEntry) bool {
		return namesRow(entry.Namespace, job.Namespace) || namesRow(entry.Namespace, job.SwitchTo)
	}
	if slices.ContainsFunc(plan, needsTheArrow) {
		return fmt.Errorf("%s needs the arrow that needs it: %w", dependency, apperrors.ErrInvalidManifest)
	}
	return nil
}
