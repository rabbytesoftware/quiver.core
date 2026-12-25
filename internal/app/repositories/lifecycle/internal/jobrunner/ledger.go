package jobrunner

import (
	"context"
	"errors"
	"log/slog"
	"maps"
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

var errApart = errors.New("goes on apart")

type ledger struct {
	queue Queue
	wake  func()
	after func(
		pause time.Duration,
		then func(),
	)

	mu       sync.Mutex
	open     map[string]func(ctx context.Context) error
<<<<<<< HEAD
	paused   map[string]int
	pauses   map[string]time.Duration
	begun    int
	isClosed bool
=======
	due      map[string]time.Time
	pauses   map[string]time.Duration
	isCalled bool
	timer    *time.Timer
>>>>>>> 0bde1c23
}

func newLedger(
	queue Queue,
	wake func(),
	after func(
		pause time.Duration,
		then func(),
	),
) *ledger {
	return &ledger{
		queue: queue, wake: wake, after: after,
		open: map[string]func(ctx context.Context) error{}, paused: map[string]int{}, pauses: map[string]time.Duration{},
	}
}

func (l *ledger) write(
	ctx context.Context,
	jobID string,
	entry func(ctx context.Context) error,
) {
	l.forget(jobID)
	err := entry(ctx)
	if errors.Is(err, errApart) {
		return
	}
	if err == nil || isRefusal(err) {
		l.startOver(jobID)
	}
	if err != nil {
		l.postpone(ctx, jobID, entry, err)
	}
}

func (l *ledger) postpone(
	ctx context.Context,
	jobID string,
	entry func(ctx context.Context) error,
	err error,
) {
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
	l.pause(jobID)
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
	delete(l.paused, jobID)
}

func (l *ledger) startOver(
	name string,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.isPaused(name) {
		return
	}
	delete(l.pauses, name)
}

func (l *ledger) settled() {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.paused, theQueue)
	delete(l.pauses, theQueue)
}

func (l *ledger) later() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pause(theQueue)
}

func (l *ledger) pause(
	name string,
) {
	if l.isPaused(name) {
		return
	}
	l.pauses[name] = min(max(2*l.pauses[name], firstPause), longestPause)
	l.begun++
	begun := l.begun
	l.paused[name] = begun
	l.after(l.pauses[name], func() { l.goOn(name, begun) })
}

func (l *ledger) isPaused(
	name string,
) bool {
	return l.paused[name] > 0
}

func (l *ledger) goOn(
	name string,
	begun int,
) {
	if l.endPause(name, begun) {
		l.wake()
	}
}

func (l *ledger) endPause(
	name string,
	begun int,
) (isOver bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.isClosed || l.paused[name] != begun {
		return false
	}
	delete(l.paused, name)
	return true
}

func (l *ledger) call() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.isCalled = true
}

func (l *ledger) retry(
	ctx context.Context,
) {
<<<<<<< HEAD
	for jobID, entry := range l.ready() {
=======
	for jobID, entry := range l.takeDue() {
>>>>>>> 0bde1c23
		l.write(ctx, jobID, entry)
	}
}

<<<<<<< HEAD
func (l *ledger) ready() map[string]func(ctx context.Context) error {
=======
func (l *ledger) takeDue() map[string]func(ctx context.Context) error {
>>>>>>> 0bde1c23
	l.mu.Lock()
	defer l.mu.Unlock()
	entries := maps.Clone(l.open)
<<<<<<< HEAD
	maps.DeleteFunc(entries, func(jobID string, _ func(ctx context.Context) error) bool { return l.isPaused(jobID) })
=======
	maps.DeleteFunc(entries, func(jobID string, _ func(ctx context.Context) error) bool { return !l.isNext(jobID) })
	l.isCalled = false
>>>>>>> 0bde1c23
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
	l.isClosed = true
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
	slog.WarnContext(ctx, "job runner: a job ended early", "job", job.ID, "ns", job.Namespace, "err", reason)
	l.finish(ctx, job, conclusion.EndingOf(reason))
}
