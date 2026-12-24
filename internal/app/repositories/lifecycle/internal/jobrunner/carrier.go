package jobrunner

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/conclusion"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/gate"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type carrier struct {
	crew       *crew
	ledger     *ledger
	queue      Queue
	runtime    Runtime
	performers map[downloadjob.Verb]Performer
	conclusion conclusion.Conclusion
	gate       *gate.Gate

	mu        sync.Mutex
	carried   map[string]*task
	replanned map[string]bool
}

func newCarrier(
	crew *crew,
	ledger *ledger,
	queue Queue,
	runtime Runtime,
	performers map[downloadjob.Verb]Performer,
	concluding conclusion.Conclusion,
	entrance *gate.Gate,
) *carrier {
	return &carrier{
		crew:       crew,
		ledger:     ledger,
		queue:      queue,
		runtime:    runtime,
		performers: performers,
		conclusion: concluding,
		gate:       entrance,
		carried:    map[string]*task{},
		replanned:  map[string]bool{},
	}
}

func (c *carrier) proceed(
	ctx context.Context,
	doing context.Context,
	job downloadjob.Job,
	orders []domainRuntime.RunOrder,
) (moved bool) {
	leave, entered, err := c.gate.Enter(doing, job)
	if err == nil && entered {
		moved, err = c.replanMoved(ctx, doing, job)
	}
	mayInstall := err == nil && entered && !moved && doing.Err() == nil
	install := func(ctx context.Context) error { return c.install(ctx, job, orders, leave) }
	if mayInstall {
		c.ledger.write(ctx, job.ID, install)
		return false
	}
	if entered {
		leave()
	}
	if err != nil && doing.Err() == nil {
		c.ledger.fail(ctx, job, err)
	}
	return moved
}

func (c *carrier) replanInTurn(
	ctx context.Context,
	doing context.Context,
	job downloadjob.Job,
) (moved, entered bool, err error) {
	leave, entered, err := c.gate.Enter(doing, job)
	if err != nil || !entered {
		return false, false, err
	}
	defer leave()
	moved, err = c.replanMoved(ctx, doing, job)
	return moved, true, err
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
	orders []domainRuntime.RunOrder,
	leave func(),
) error {
	carrying, steps := newTask(ctx, job)
	awaited := c.take(steps, orders)
	err := c.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageInstalling)
	isCarried := err == nil && c.crew.spawn(ctx, func() {
		defer leave()
		c.carryOut(ctx, carrying, job, awaited)
	})
	if isCarried {
		return nil
	}
	c.ended(job.ID)
	if err == nil || isRefusal(err) {
		leave()
	}
	return err
}

func (c *carrier) take(
	steps *task,
	orders []domainRuntime.RunOrder,
) (awaited map[domain.Namespace]<-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	awaited = make(map[domain.Namespace]<-chan struct{}, len(orders))
	for _, order := range orders {
		steps.installs = append(steps.installs, order.Namespace)
		other := c.installerOf(order.Namespace)
		if other == nil {
			continue
		}
		awaited[order.Namespace] = other.over
	}
	c.carried[steps.jobID] = steps
	return awaited
}

func (c *carrier) installerOf(
	ns domain.Namespace,
) *task {
	for _, steps := range c.carried {
		if slices.Contains(steps.installs, ns) {
			return steps
		}
	}
	return nil
}

func (c *carrier) withoutThoseOfOthers(
	orders []domainRuntime.RunOrder,
) []domainRuntime.RunOrder {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(orders), func(order domainRuntime.RunOrder) bool {
		return c.installerOf(order.Namespace) != nil
	})
}

func (c *carrier) carryOut(
	ctx context.Context,
	carrying context.Context,
	job downloadjob.Job,
	awaited map[domain.Namespace]<-chan struct{},
) {
	defer c.ended(job.ID)
	conclude := func(ctx context.Context) error { return c.conclusion.Done(ctx, job) }
	err := c.awaitOthers(carrying, awaited)
	if err == nil {
		err = c.performers[job.Verb].CarryOut(carrying, job)
	}
	if err == nil {
		c.ledger.write(ctx, job.ID, conclude)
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

func (c *carrier) awaitOthers(
	ctx context.Context,
	awaited map[domain.Namespace]<-chan struct{},
) error {
	for ns, over := range awaited {
		if err := c.awaitInstalled(ctx, ns, over); err != nil {
			return err
		}
	}
	return nil
}

func (c *carrier) awaitInstalled(
	ctx context.Context,
	ns domain.Namespace,
	over <-chan struct{},
) error {
	ended, stop, err := c.runtime.ListenEnded(ctx, ns)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", ns, err)
	}
	defer stop()
	rt, err := c.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	if rt != nil && rt.State.IsInstalled() {
		return nil
	}
	select {
	case <-ended:
		return nil
	case <-over:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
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

func (c *carrier) isAtWorkOn(
	ns domain.Namespace,
) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.ContainsFunc(slices.Collect(maps.Values(c.carried)), func(steps *task) bool { return steps.namespace == ns })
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
