package jobrunner

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/conclusion"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	firstPause   = time.Second
	longestPause = time.Minute
	theQueue     = ""
)

type ledger struct {
	queue Queue
	wake  func()

	mu       sync.Mutex
	open     map[string]func(ctx context.Context) error
	due      map[string]time.Time
	pauses   map[string]time.Duration
	isCalled bool
	timer    *time.Timer
}

func newLedger(
	queue Queue,
	wake func(),
) *ledger {
	return &ledger{
		queue: queue, wake: wake,
		open: map[string]func(ctx context.Context) error{}, due: map[string]time.Time{}, pauses: map[string]time.Duration{},
	}
}

func (l *ledger) write(
	ctx context.Context,
	jobID string,
	entry func(ctx context.Context) error,
) {
	l.forget(jobID)
	err := entry(ctx)
	if err == nil || isRefusal(err) {
		l.startOver(jobID)
	}
	if err == nil {
		return
	}
	if isRefusal(err) {
		slog.InfoContext(ctx, "job runner: a job went on without this", "job", jobID, "err", err)
		return
	}
	slog.ErrorContext(ctx, "job runner: the queue could not be written, trying again later", "job", jobID, "err", err)
	l.hold(jobID, entry)
}

func (l *ledger) hold(
	jobID string,
	entry func(ctx context.Context) error,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.open[jobID] = entry
	l.postpone(jobID)
}

func (l *ledger) await(
	jobID string,
	entry func(ctx context.Context) error,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.open[jobID] = entry
}

func isRefusal(
	err error,
) bool {
	if _, isPostponed := errors.AsType[*conclusion.PostponedError](err); isPostponed {
		return false
	}
	return errors.Is(err, apperrors.ErrDownloadNotFound) ||
		errors.Is(err, apperrors.ErrDownloadFinished) ||
		errors.Is(err, apperrors.ErrDownloadAlreadyInstalling) ||
		errors.Is(err, apperrors.ErrStateViolation)
}

func (l *ledger) forget(
	jobID string,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.open, jobID)
	delete(l.due, jobID)
}

func (l *ledger) startOver(
	name string,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, isPostponed := l.due[name]; isPostponed {
		return
	}
	delete(l.pauses, name)
}

func (l *ledger) settled() {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.due, theQueue)
	delete(l.pauses, theQueue)
}

func (l *ledger) later() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.postpone(theQueue)
}

func (l *ledger) postpone(
	name string,
) {
	if !l.isDue(name) {
		return
	}
	l.pauses[name] = min(max(2*l.pauses[name], firstPause), longestPause)
	l.due[name] = time.Now().Add(l.pauses[name])
	l.arm()
}

func (l *ledger) isDue(
	name string,
) bool {
	return !time.Now().Before(l.due[name])
}

func (l *ledger) arm() {
	if l.timer != nil {
		l.timer.Stop()
	}
	if len(l.due) == 0 {
		return
	}
	next := slices.MinFunc(slices.Collect(maps.Values(l.due)), time.Time.Compare)
	l.timer = time.AfterFunc(time.Until(next), l.wake)
}

func (l *ledger) call() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.isCalled = true
}

func (l *ledger) retry(
	ctx context.Context,
) {
	for jobID, entry := range l.takeDue() {
		l.write(ctx, jobID, entry)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.arm()
}

func (l *ledger) takeDue() map[string]func(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.isDue(theQueue) {
		delete(l.due, theQueue)
	}
	entries := maps.Clone(l.open)
	maps.DeleteFunc(entries, func(jobID string, _ func(ctx context.Context) error) bool { return !l.isNext(jobID) })
	l.isCalled = false
	return entries
}

func (l *ledger) isNext(
	jobID string,
) bool {
	if _, hasItsTime := l.due[jobID]; hasItsTime {
		return l.isDue(jobID)
	}
	return l.isCalled
}

func (l *ledger) holds(
	jobID string,
) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, held := l.open[jobID]
	return held
}

func (l *ledger) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.timer != nil {
		l.timer.Stop()
	}
}

func (l *ledger) finish(
	ctx context.Context,
	job downloadjob.Job,
	ending downloadjob.Ending,
) {
	l.write(ctx, job.ID, func(ctx context.Context) error {
		return l.queue.Finish(context.WithoutCancel(ctx), job.ID, ending)
	})
}

func (l *ledger) fail(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) {
	slog.WarnContext(ctx, "job runner: a job failed", "job", job.ID, "ns", job.Namespace, "err", reason)
	l.finish(ctx, job, failureOf(reason))
}

func failureOf(
	reason error,
) downloadjob.Ending {
	code, sentence, detail := apperrors.Describe(reason)
	return downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: code, Message: sentence, Detail: detail}
}
