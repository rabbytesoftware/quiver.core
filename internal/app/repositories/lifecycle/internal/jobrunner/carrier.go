package jobrunner

import (
	"context"
	"fmt"
	"maps"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type carrier struct {
	crew       *crew
	ledger     *ledger
	queue      Queue
	performers map[downloadjob.Verb]Performer

	mu        sync.Mutex
	carried   map[string]*task
	replanned map[string]bool
}

func newCarrier(
	crew *crew,
	ledger *ledger,
	queue Queue,
	performers map[downloadjob.Verb]Performer,
) *carrier {
	return &carrier{
		crew:       crew,
		ledger:     ledger,
		queue:      queue,
		performers: performers,
		carried:    map[string]*task{},
		replanned:  map[string]bool{},
	}
}

func (c *carrier) proceed(
	ctx context.Context,
	doing context.Context,
	job downloadjob.Job,
) (moved bool) {
	moved, err := c.replanMoved(ctx, doing, job)
	if doing.Err() != nil || moved {
		return moved
	}
	if err != nil {
		c.ledger.fail(ctx, job, err)
		return false
	}
	c.ledger.write(ctx, job.ID, func(ctx context.Context) error { return c.install(ctx, job) })
	return false
}

func (c *carrier) replanMoved(
	ctx context.Context,
	doing context.Context,
	job downloadjob.Job,
) (moved bool, err error) {
	target, moved, err := c.performers[job.Verb].Judge(doing, job)
	if err != nil || !moved || doing.Err() != nil {
		return false, err
	}
	if c.wasReplanned(job.ID) {
		return false, fmt.Errorf("download %s: %w", job.Namespace, apperrors.ErrReleaseMoved)
	}
	c.ledger.write(ctx, job.ID, func(ctx context.Context) error { return c.replan(ctx, job, target) })
	return true, nil
}

func (c *carrier) wasReplanned(
	jobID string,
) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.replanned[jobID]
}

func (c *carrier) replan(
	ctx context.Context,
	job downloadjob.Job,
	target domain.Available,
) error {
	if err := c.queue.Replan(context.WithoutCancel(ctx), job.ID, target, job.Retired); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.replanned[job.ID] = true
	return nil
}

func (c *carrier) install(
	ctx context.Context,
	job downloadjob.Job,
) error {
	carrying, steps := newTask(ctx, job)
	c.mu.Lock()
	c.carried[job.ID] = steps
	c.mu.Unlock()
	err := c.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageInstalling)
	if err != nil || !c.crew.spawn(ctx, func() { c.carryOut(ctx, carrying, job) }) {
		c.ended(job.ID)
	}
	return err
}

func (c *carrier) carryOut(
	ctx context.Context,
	carrying context.Context,
	job downloadjob.Job,
) {
	defer c.ended(job.ID)
	err := c.performers[job.Verb].CarryOut(carrying, job)
	if err == nil {
		c.ledger.finish(ctx, job, downloadjob.Ending{Outcome: downloadjob.StageDone})
		return
	}
	if ctx.Err() != nil {
		return
	}
	if carrying.Err() != nil {
		err = context.Cause(carrying)
	}
	c.ledger.fail(ctx, job, err)
}

func (c *carrier) ended(
	jobID string,
) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.carried[jobID].stop(nil)
	delete(c.carried, jobID)
}

func (c *carrier) carries(
	jobID string,
) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.carried[jobID] != nil
}

func (c *carrier) abandon(
	ns domain.Namespace,
) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, steps := range c.carried {
		if steps.namespace != ns {
			continue
		}
		steps.stop(apperrors.ErrInterrupted)
	}
}

func (c *carrier) forget(
	isGone func(jobID string) bool,
) {
	c.mu.Lock()
	defer c.mu.Unlock()
	maps.DeleteFunc(c.replanned, func(jobID string, _ bool) bool { return isGone(jobID) })
}
