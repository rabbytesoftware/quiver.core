package jobrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/conclusion"
<<<<<<< HEAD
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/steering"
=======
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/gate"
>>>>>>> 0bde1c23
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const stopShare = 2

type JobRunner interface {
	steering.Steering

	Recover(
		ctx context.Context,
	)
	Start(
		ctx context.Context,
	)
	Stop(
		ctx context.Context,
	) error
	Wake()
	Abandon(
		ns domain.Namespace,
	)
}

type jobRunner struct {
	queue    Queue
	holding  Holding
	crew     *crew
	ledger   *ledger
	recovery *recovery
	sizer    *sizer
	fetcher  *fetcher
	carrier  *carrier
	gate     *gate.Gate

	settleRows func(
		ctx context.Context,
	) (hasSettled bool, err error)
}

func New(
	queue Queue,
	runtime Runtime,
	performers map[downloadjob.Verb]Performer,
	holding Holding,
	families gate.Families,
	lives func(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error),
	settleRows func(
		ctx context.Context,
<<<<<<< HEAD
	) error,
	after func(
		pause time.Duration,
		then func(),
	),
) JobRunner {
	crew := newCrew()
	ledger := newLedger(queue, crew.wake, after)
	ending := conclusion.New(queue, runtime, concludersOf(performers))
	carrier := newCarrier(crew, ledger, queue, runtime, performers, ending)
=======
	) (hasSettled bool, err error),
) JobRunner {
	crew := newCrew()
	ledger := newLedger(queue, crew.wake)
	entrance := gate.New(families)
	conclude := conclusion.New(queue, finishersOf(performers)).Done
	families.OnFree(crew.wake)
	carrier := newCarrier(crew, ledger, queue, runtime, performers, conclude, entrance)
>>>>>>> 0bde1c23
	sizer := newSizer(crew, ledger, queue, runtime, performers, holding, carrier)
	return &jobRunner{
		queue:    queue,
		holding:  holding,
		crew:     crew,
		ledger:   ledger,
<<<<<<< HEAD
		recovery: newRecovery(ledger, queue, runtime, performers, holding, lives, ending, carrier),
=======
		recovery: newRecovery(ledger, queue, runtime, performers, conclude, entrance, holding, lives),
>>>>>>> 0bde1c23
		sizer:    sizer,
		fetcher:  newFetcher(crew, ledger, queue, runtime, performers, holding, sizer, carrier),
		carrier:  carrier,
		gate:     entrance,

		settleRows: settleRows,
	}
}

<<<<<<< HEAD
func concludersOf(
	performers map[downloadjob.Verb]Performer,
) map[downloadjob.Verb]conclusion.Concluder {
	concluders := make(map[downloadjob.Verb]conclusion.Concluder, len(performers))
	for verb, performer := range performers {
		concluder, concludes := performer.(conclusion.Concluder)
		if !concludes {
			continue
		}
		concluders[verb] = concluder
	}
	return concluders
}

func (r *jobRunner) Recover(
=======
func finishersOf(
	performers map[downloadjob.Verb]Performer,
) map[downloadjob.Verb]conclusion.Finisher {
	finishers := make(map[downloadjob.Verb]conclusion.Finisher, len(performers))
	for verb, performer := range performers {
		finisher, finishes := performer.(conclusion.Finisher)
		if !finishes {
			continue
		}
		finishers[verb] = finisher
	}
	return finishers
}

func (r *jobRunner) Start(
>>>>>>> 0bde1c23
	ctx context.Context,
) {
	queue, err := r.queue.Queue(context.WithoutCancel(ctx))
	if err != nil {
		slog.ErrorContext(ctx, "job runner: the queue could not be read, its jobs are recovered later", "err", err)
		return
	}
	r.recovery.recover(ctx, queue)
}

func (r *jobRunner) Start(
	ctx context.Context,
) {
	r.crew.running.Go(ctx, r.run)
}

func (r *jobRunner) GoOn() {
	r.recovery.listen()
	r.Wake()
}

func (r *jobRunner) Stop(
	ctx context.Context,
) error {
	defer r.ledger.close()
	waiting, cancel := shutdown.Share(ctx, stopShare)
	defer cancel()
	if err := r.crew.running.Stop(waiting); err != nil {
		return fmt.Errorf("job runner: stop: %w", err)
	}
	return nil
}

func (r *jobRunner) Wake() {
	r.ledger.call()
	r.crew.wake()
}

func (r *jobRunner) Cancel(
	jobID string,
) (isCancelled bool) {
	return r.carrier.cancel(jobID)
}

func (r *jobRunner) Abandon(
	ns domain.Namespace,
) {
	r.carrier.abandon(ns)
	r.Wake()
}

func (r *jobRunner) run(
	ctx context.Context,
) {
	for ctx.Err() == nil {
		r.goOn(ctx)
		select {
		case <-r.crew.signal:
		case <-ctx.Done():
		}
	}
}

func (r *jobRunner) goOn(
	ctx context.Context,
) {
	hasSettled, unsettled := r.settleRows(ctx)
	if hasSettled {
		r.ledger.call()
	}
	err := r.step(ctx)
	if isRefusal(err) {
		err = nil
	}
	err = errors.Join(unsettled, err)
	if err == nil {
		r.ledger.settled()
		return
	}
	slog.ErrorContext(ctx, "job runner: the queue did not go on, trying again later", "err", err)
	r.ledger.later()
}

func (r *jobRunner) step(
	ctx context.Context,
) error {
	r.ledger.retry(ctx)
<<<<<<< HEAD
	r.recovery.restoreWaiting(ctx)
	r.recovery.goOn(ctx)
=======
	if r.recovery.restoreWaiting(ctx) {
		r.crew.wake()
	}
	running := r.fetcher.running()
>>>>>>> 0bde1c23
	queue, err := r.queue.Queue(context.WithoutCancel(ctx))
	if err != nil {
		return err
	}
	if !r.recovery.done {
		r.recovery.recover(ctx, queue)
		r.crew.wake()
		return nil
	}
	r.recovery.goOn(ctx)
	r.forgetGone(queue)
	r.takeBack(ctx, queue)
	next, waits := r.gate.Next(ctx, queue, running)
	if r.fetcher.stopReplaced(queue, next) {
		return nil
	}
	err = r.holding.Sweep(func() (downloadjob.Queue, error) { return r.queue.Queue(context.WithoutCancel(ctx)) })
	if err != nil {
		slog.WarnContext(ctx, "job runner: delete the folders no job needs", "err", err)
	}
	if err := r.fetcher.requeueReplaced(ctx, queue, next); err != nil {
		return err
	}
	if err := r.fetcher.lead(ctx, queue); err != nil {
		return err
	}
	r.sizer.start(ctx, queue)
	if queue.Paused || !waits || next.ID == running {
		return nil
	}
	return r.fetcher.start(ctx, next)
}

func (r *jobRunner) takeBack(
	ctx context.Context,
	queue downloadjob.Queue,
) {
	for _, jobID := range r.gate.Returning(ctx, queue) {
		r.gate.TakeBack(jobID)
		r.sizer.askAgain(jobID)
	}
}

func (r *jobRunner) forgetGone(
	queue downloadjob.Queue,
) {
	isGone := func(jobID string) bool {
		job, found := queue.Find(jobID)
		return !found || !job.Stage.Waiting()
	}
	r.sizer.forget(isGone)
	r.fetcher.forget(isGone)
	r.carrier.forget(isGone)
	r.gate.Forget(isGone)
}
