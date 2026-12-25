package jobrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	ending conclusion.Conclusion,
	entrance *gate.Gate,
) *carrier {
	return &carrier{
		crew:       crew,
		ledger:     ledger,
		queue:      queue,
		runtime:    runtime,
		performers: performers,
		conclusion: ending,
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
	job.Target = target
	retired, err := c.retiredBy(ctx, job)
	if err != nil {
		return err
	}
	if err := c.queue.Replan(context.WithoutCancel(ctx), job.ID, target, retired); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.replanned[job.ID] = true
	return nil
}

func (c *carrier) retiredBy(
	ctx context.Context,
	job downloadjob.Job,
) ([]domain.Namespace, error) {
	switcher, switches := c.performers[job.Verb].(Switcher)
	if !switches {
		return job.Retired, nil
	}
	return switcher.Retired(ctx, job)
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
	isCarried := err == nil && c.crew.spawn(ctx, func() { c.carryOut(ctx, carrying, job, awaited, leave) })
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
	leave func(),
) {
	defer c.ended(job.ID)
	err := c.perform(carrying, job, awaited)
	if err != nil && ctx.Err() != nil {
		leave()
		return
	}
	if err != nil && carrying.Err() != nil {
		err = context.Cause(carrying)
	}
	if err == nil {
		c.over(ctx, job, leave)
		return
	}
	if c.goesOn(ctx, job, err) {
		c.goOnWith(ctx, job, err, leave)
		return
	}
	c.ledger.fail(ctx, job, err)
	leave()
}

func (c *carrier) perform(
	carrying context.Context,
	job downloadjob.Job,
	awaited map[domain.Namespace]<-chan struct{},
) error {
	if err := c.awaitOthers(carrying, awaited); err != nil {
		return err
	}
	if err := c.begin(carrying, job.ID); err != nil {
		return err
	}
	return c.performers[job.Verb].CarryOut(carrying, job)
}

func (c *carrier) over(
	ctx context.Context,
	job downloadjob.Job,
	leave func(),
) {
	if job.SwitchTo == "" {
		c.ledger.write(ctx, job.ID, func(ctx context.Context) error { return c.conclusion.Done(ctx, job) })
		leave()
		return
	}
	c.apart(ctx, job.ID, thenLeave(leave, func(ctx context.Context) error {
		if err := c.conclusion.RecordSteps(ctx, job); err != nil {
			return err
		}
		return c.conclusion.Conclude(ctx, job, apperrors.ErrInterrupted)
	}))
}

func (c *carrier) goOnWith(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
	leave func(),
) {
	slog.WarnContext(ctx, "job runner: a job isn't finished, going on with it", "job", job.ID, "ns", job.Namespace, "err", reason)
	c.apart(ctx, job.ID, thenLeave(leave, func(ctx context.Context) error {
		return c.conclusion.Conclude(ctx, job, reason)
	}))
}

func thenLeave(
	leave func(),
	entry func(
		ctx context.Context,
	) error,
) func(
	ctx context.Context,
) error {
	return func(ctx context.Context) error {
		err := entry(ctx)
		if err == nil || isRefusal(err) {
			leave()
		}
		return err
	}
}

func (c *carrier) apart(
	ctx context.Context,
	jobID string,
	entry func(
		ctx context.Context,
	) error,
) {
	defer c.ledger.tell()
	err := entry(ctx)
	if err == nil || isRefusal(err) {
		c.ledger.startOver(jobID)
	}
	if err == nil || ctx.Err() != nil {
		return
	}
	c.ledger.postpone(ctx, jobID, c.spawning(jobID, entry), err)
}

func (c *carrier) spawning(
	jobID string,
	entry func(
		ctx context.Context,
	) error,
) func(
	ctx context.Context,
) error {
	return func(ctx context.Context) error {
		c.spawnApart(ctx, jobID, entry)
		return errApart
	}
}

func (c *carrier) spawnApart(
	ctx context.Context,
	jobID string,
	entry func(
		ctx context.Context,
	) error,
) {
	c.crew.spawn(ctx, func() { c.apart(ctx, jobID, entry) })
}

func (c *carrier) goesOn(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) bool {
	if errors.Is(reason, downloadjob.ErrCancelled) {
		return true
	}
	if job.SwitchTo == "" || conclusion.IsLasting(reason) {
		return false
	}
	isOver, err := c.conclusion.EndedWell(ctx, job)
	return isOver || err != nil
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

func (c *carrier) begin(
	carrying context.Context,
	jobID string,
) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.carried[jobID].mayCancel = false
	return context.Cause(carrying)
}

func (c *carrier) cancel(
	jobID string,
) (isCancelled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	steps := c.carried[jobID]
	if steps == nil || !steps.mayCancel {
		return false
	}
	steps.stop(downloadjob.ErrCancelled)
	return true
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
