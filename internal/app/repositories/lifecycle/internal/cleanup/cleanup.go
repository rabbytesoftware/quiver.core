package cleanup

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Cleanup struct {
	library   Library
	queue     Queue
	manifests Manifests
	letGo     LetGoFn
	hasLooked bool
}

func New(
	library Library,
	queue Queue,
	manifests Manifests,
	letGo LetGoFn,
) *Cleanup {
	return &Cleanup{library: library, queue: queue, manifests: manifests, letGo: letGo}
}

func (c *Cleanup) LookOnce(
	ctx context.Context,
) error {
	if c.hasLooked {
		return nil
	}
	isSettled, err := c.isSettled(ctx)
	if err != nil || !isSettled {
		return err
	}
	rows, err := c.rows(ctx)
	if err != nil {
		return err
	}
	c.hasLooked = true
	for _, row := range rows {
		if row.Metadata.UserInstalled {
			continue
		}
		c.letGo(ctx, row.Namespace, c.isNamedByAnother(row.Namespace))
	}
	return nil
}

func (c *Cleanup) isSettled(
	ctx context.Context,
) (bool, error) {
	queue, err := c.queue.Queue(ctx)
	if err != nil {
		return false, fmt.Errorf("look for dependencies nobody needs: %w", err)
	}
	isHalfDone := slices.ContainsFunc(queue.Jobs, func(job downloadjob.Job) bool {
		return job.Stage == downloadjob.StageInstalling
	})
	if isHalfDone {
		return false, nil
	}
	return c.isEveryManifestBack(ctx)
}

func (c *Cleanup) isEveryManifestBack(
	ctx context.Context,
) (bool, error) {
	for _, ns := range c.manifests.Unrestored() {
		row, err := c.library.Get(ctx, ns)
		if errors.Is(err, apperrors.ErrNotFound) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("is the manifest of %s back: %w", ns, err)
		}
		if c.manifests.Installed(ns, domain.Available{Ref: row.Resolved.Ref, Commit: row.Resolved.Commit}) != nil {
			return false, nil
		}
	}
	return true, nil
}

func (c *Cleanup) rows(
	ctx context.Context,
) (rows []models.VersionView, err error) {
	arrows, err := c.library.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("look for dependencies nobody needs: %w", err)
	}
	for _, arrow := range arrows {
		rows = append(rows, arrow.Versions...)
	}
	return rows, nil
}

func (c *Cleanup) isNamedByAnother(
	dependency domain.Namespace,
) IsNamedFn {
	return func(
		ctx context.Context,
	) (bool, error) {
		return c.isNamed(ctx, dependency)
	}
}

func (c *Cleanup) isNamed(
	ctx context.Context,
	dependency domain.Namespace,
) (bool, error) {
	rows, err := c.rows(ctx)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		arrow, err := c.library.Get(ctx, row.Namespace)
		if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
			return false, fmt.Errorf("does %s name %s: %w", row.Namespace, dependency, err)
		}
		if err == nil && names(arrow, dependency) {
			return true, nil
		}
	}
	return false, nil
}
