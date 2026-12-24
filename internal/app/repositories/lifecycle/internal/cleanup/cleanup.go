package cleanup

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Cleanup struct {
	library   Library
	queue     Queue
	manifests Manifests
	letGo     func(
		ctx context.Context,
		dependency domain.Namespace,
	)
	hasLooked bool
}

func New(
	library Library,
	queue Queue,
	manifests Manifests,
	letGo func(
		ctx context.Context,
		dependency domain.Namespace,
	),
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
	dependencies, err := c.dependencies(ctx)
	if err != nil {
		return err
	}
	c.hasLooked = true
	for _, dependency := range dependencies {
		c.letGo(ctx, dependency)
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
	return !isHalfDone && len(c.manifests.Unrestored()) == 0, nil
}

func (c *Cleanup) dependencies(
	ctx context.Context,
) (found []domain.Namespace, err error) {
	arrows, err := c.library.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("look for dependencies nobody needs: %w", err)
	}
	for _, arrow := range arrows {
		found = append(found, dependenciesOf(arrow)...)
	}
	return found, nil
}
