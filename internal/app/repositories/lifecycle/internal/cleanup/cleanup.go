package cleanup

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Cleanup struct {
	library   Library
	queue     Queue
	manifests Manifests
	letGo     LetGoFn
	platform  domain.OS
	hasLooked bool
}

func New(
	library Library,
	queue Queue,
	manifests Manifests,
	letGo LetGoFn,
	platform domain.OS,
) *Cleanup {
	return &Cleanup{library: library, queue: queue, manifests: manifests, letGo: letGo, platform: platform}
}

func (c *Cleanup) LookOnce(
	ctx context.Context,
) error {
	if c.hasLooked {
		return nil
	}
	rows, err := c.rows(ctx)
	if err != nil {
		return err
	}
	isSettled, err := c.isSettled(ctx, rows)
	if err != nil || !isSettled {
		return err
	}
	c.hasLooked = true
	for _, row := range rows {
		if !row.Metadata.Dropped {
			continue
		}
		c.letGo(ctx, row.Namespace, c.isNamedByAnother(row.Namespace))
	}
	return nil
}

func (c *Cleanup) isSettled(
	ctx context.Context,
	rows []models.VersionView,
) (bool, error) {
	queue, err := c.queue.Queue(ctx)
	if err != nil {
		return false, fmt.Errorf("look for what an update dropped: %w", err)
	}
	isHalfDone := slices.ContainsFunc(queue.Jobs, func(job downloadjob.Job) bool {
		return job.Stage == downloadjob.StageInstalling
	})
	return !isHalfDone && c.isEveryManifestBack(rows), nil
}

func (c *Cleanup) isEveryManifestBack(
	rows []models.VersionView,
) bool {
	unrestored := c.manifests.Unrestored()
	return !slices.ContainsFunc(rows, func(row models.VersionView) bool {
		installed := domain.Available{Ref: row.Metadata.Resolved.Ref, Commit: row.Metadata.Resolved.Commit}
		return slices.Contains(unrestored, row.Namespace) && c.manifests.Installed(row.Namespace, installed) != nil
	})
}

func (c *Cleanup) rows(
	ctx context.Context,
) (rows []models.VersionView, err error) {
	arrows, err := c.library.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("look for what an update dropped: %w", err)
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
		rows, err := c.rows(ctx)
		return c.isNamed(rows, dependency), err
	}
}

func (c *Cleanup) isNamed(
	rows []models.VersionView,
	dependency domain.Namespace,
) bool {
	return slices.ContainsFunc(rows, func(row models.VersionView) bool {
		return names(row.Metadata.Targets[c.platform], dependency)
	})
}
