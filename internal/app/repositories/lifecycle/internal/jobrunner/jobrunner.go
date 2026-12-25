package jobrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/conclusion"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/steering"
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
		concludedLate func(
			ctx context.Context,
		),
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

	settleRows func(
		ctx context.Context,
	) error
	concludedLate func(
		ctx context.Context,
	)
}

func New(
	queue Queue,
	runtime Runtime,
	performers map[downloadjob.Verb]Performer,
	holding Holding,
	lives func(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error),
	settleRows func(
		ctx context.Context,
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
	sizer := newSizer(crew, ledger, queue, runtime, performers, holding, carrier)
	return &jobRunner{
		queue:    queue,
		holding:  holding,
		crew:     crew,
		ledger:   ledger,
		recovery: newRecovery(ledger, queue, runtime, performers, holding, lives, ending, carrier),
		sizer:    sizer,
		fetcher:  newFetcher(crew, ledger, queue, runtime, performers, holding, sizer, carrier),
		carrier:  carrier,

		settleRows: settleRows,
	}
}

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
	concludedLate func(
		ctx context.Context,
	),
) {
	if r.recovery.isPutOff() {
		r.concludedLate = concludedLate
	}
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
	unsettled := r.settleRows(ctx)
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
	r.recovery.restoreWaiting(ctx)
	r.recovery.goOn(ctx)
	r.tellConcluded(ctx)
	queue, err := r.queue.Queue(context.WithoutCancel(ctx))
	if err != nil {
		return err
	}
	if !r.recovery.done {
		r.recovery.recover(ctx, queue)
		r.Wake()
		return nil
	}
	r.forgetGone(queue)
	if r.fetcher.stopReplaced(queue) {
		return nil
	}
	err = r.holding.Sweep(func() (downloadjob.Queue, error) { return r.queue.Queue(context.WithoutCancel(ctx)) })
	if err != nil {
		slog.WarnContext(ctx, "job runner: delete the folders no job needs", "err", err)
	}
	if err := r.fetcher.requeueReplaced(ctx, queue); err != nil {
		return err
	}
	r.sizer.start(ctx, queue)
	return r.fetcher.start(ctx, queue)
}

func (r *jobRunner) tellConcluded(
	ctx context.Context,
) {
	if r.concludedLate == nil || r.recovery.isPutOff() {
		return
	}
	r.concludedLate(ctx)
	r.concludedLate = nil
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
}
