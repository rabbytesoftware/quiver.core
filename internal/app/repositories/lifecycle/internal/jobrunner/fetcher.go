package jobrunner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type fetcher struct {
	crew       *crew
	ledger     *ledger
	queue      Queue
	runtime    Runtime
	performers map[downloadjob.Verb]Performer
	holding    Holding
	sizer      *sizer
	carrier    *carrier

	mu        sync.Mutex
	fetching  *task
	refreshed map[string]bool
}

func newFetcher(
	crew *crew,
	ledger *ledger,
	queue Queue,
	runtime Runtime,
	performers map[downloadjob.Verb]Performer,
	holding Holding,
	sizer *sizer,
	carrier *carrier,
) *fetcher {
	return &fetcher{
		crew:       crew,
		ledger:     ledger,
		queue:      queue,
		runtime:    runtime,
		performers: performers,
		holding:    holding,
		sizer:      sizer,
		carrier:    carrier,
		refreshed:  map[string]bool{},
	}
}

func (f *fetcher) stopReplaced(
	queue downloadjob.Queue,
) (ending bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fetching == nil {
		return false
	}
	front, waiting := queue.Front()
	mayGoOn := waiting && !queue.Paused && f.fetching.jobID == front.ID
	if mayGoOn {
		return false
	}
	f.fetching.stop(nil)
	return true
}

func (f *fetcher) requeueReplaced(
	ctx context.Context,
	queue downloadjob.Queue,
) error {
	front, _ := queue.Front()
	for _, job := range queue.Waiting() {
		if job.Stage != downloadjob.StageDownloading || job.ID == front.ID {
			continue
		}
		if err := f.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageQueued); err != nil {
			return err
		}
	}
	return nil
}

func (f *fetcher) start(
	ctx context.Context,
	queue downloadjob.Queue,
) error {
	front, waiting := queue.Front()
	if queue.Paused || !waiting {
		return nil
	}
	if f.isTaken(front.ID) {
		return nil
	}
	known, sized := f.sizer.known(front.ID)
	if !sized {
		return nil
	}
	isStill, err := f.isStillInFront(ctx, front)
	if err != nil || !isStill {
		return err
	}
	if err := f.enterDownloading(ctx, front); err != nil {
		return err
	}
	fetching, download := newTask(ctx, front)
	f.mu.Lock()
	f.fetching = download
	f.mu.Unlock()
	if !f.crew.spawn(ctx, func() { f.download(ctx, fetching, front, known) }) {
		f.ended()
	}
	return nil
}

func (f *fetcher) isStillInFront(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error) {
	queue, err := f.queue.Queue(context.WithoutCancel(ctx))
	if err != nil {
		return false, err
	}
	front, waiting := queue.Front()
	isTheSame := front.ID == job.ID && front.Stage == job.Stage && front.Target == job.Target
	return waiting && !queue.Paused && isTheSame, nil
}

func (f *fetcher) isTaken(
	jobID string,
) bool {
	return f.isBusy() || f.ledger.holds(jobID) || f.carrier.carries(jobID)
}

func (f *fetcher) isBusy() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fetching != nil
}

func (f *fetcher) enterDownloading(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if job.Stage == downloadjob.StageDownloading {
		return nil
	}
	return f.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageDownloading)
}

func (f *fetcher) download(
	ctx context.Context,
	fetching context.Context,
	job downloadjob.Job,
	known sizes,
) {
	defer f.ended()
	orders, err := f.fetch(fetching, job, known)
	if fetching.Err() != nil {
		return
	}
	if err == nil {
		f.proceed(ctx, fetching, job, orders)
		return
	}
	if errors.Is(err, apperrors.ErrChecksumMismatch) {
		err = f.planAgain(ctx, fetching, job, err)
	}
	if err != nil && fetching.Err() == nil {
		f.ledger.fail(ctx, job, err)
	}
}

func (f *fetcher) ended() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fetching.stop(nil)
	f.fetching = nil
}

func (f *fetcher) proceed(
	ctx context.Context,
	fetching context.Context,
	job downloadjob.Job,
	orders []domainRuntime.RunOrder,
) {
	if f.carrier.proceed(ctx, fetching, job, orders) {
		f.sizer.askAgain(job.ID)
	}
}

func (f *fetcher) planAgain(
	ctx context.Context,
	fetching context.Context,
	job downloadjob.Job,
	mismatch error,
) error {
	moved, err := f.carrier.replanMoved(ctx, fetching, job)
	if err != nil {
		return err
	}
	if !moved && f.wasRefreshed(job.ID) {
		return mismatch
	}
	if !moved {
		err = f.refresh(fetching, job)
	}
	isCutOff := fetching.Err() != nil
	if err != nil && !isCutOff {
		return err
	}
	f.sizer.askAgain(job.ID)
	return err
}

func (f *fetcher) wasRefreshed(
	jobID string,
) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refreshed[jobID]
}

func (f *fetcher) refresh(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if refresher, reads := f.performers[job.Verb].(Refresher); reads {
		if err := refresher.Refresh(ctx, job); err != nil {
			return err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refreshed[job.ID] = true
	return nil
}

func (f *fetcher) fetch(
	ctx context.Context,
	job downloadjob.Job,
	known sizes,
) (orders []domainRuntime.RunOrder, err error) {
	err = f.holding.Claim(job)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", apperrors.ErrDownloadFailed, err)
	}
	orders, err = f.performers[job.Verb].PrepareOrders(ctx, job)
	if err != nil {
		return nil, err
	}
	own := f.carrier.withoutThoseOfOthers(orders)
	counted := known.of(own)
	if len(own) < len(orders) {
		f.queue.Report(context.WithoutCancel(ctx), job.ID, counted.progress())
	}
	for _, order := range own {
		counted, err = f.fetchOne(ctx, job, order, counted)
		if err != nil {
			return nil, err
		}
	}
	return orders, nil
}

func (f *fetcher) fetchOne(
	ctx context.Context,
	job downloadjob.Job,
	order domainRuntime.RunOrder,
	counted sizes,
) (sizes, error) {
	err := f.runtime.Fetch(ctx, order, func(progress downloadjob.Progress) {
		counted = counted.with(order.Namespace, progress)
		f.queue.Report(context.WithoutCancel(ctx), job.ID, counted.progress())
	})
	return counted, err
}

func (f *fetcher) forget(
	isGone func(jobID string) bool,
) {
	f.mu.Lock()
	defer f.mu.Unlock()
	maps.DeleteFunc(f.refreshed, func(jobID string, _ bool) bool { return isGone(jobID) })
}
