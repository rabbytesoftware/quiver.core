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
)

type ledger struct {
	queue Queue
	wake  func()

	mu        sync.Mutex
	unwritten map[string]func(ctx context.Context) error
	isDue     bool
	pause     time.Duration
	timer     *time.Timer
}

func newLedger(
	queue Queue,
	wake func(),
) *ledger {
	return &ledger{queue: queue, wake: wake, unwritten: map[string]func(ctx context.Context) error{}}
}

func (l *ledger) write(
	ctx context.Context,
	jobID string,
	entry func(ctx context.Context) error,
) {
	l.forget(jobID)
	err := entry(ctx)
	if err == nil {
		return
	}
	if isRefusal(err) {
		slog.InfoContext(ctx, "job runner: a job went on without this", "job", jobID, "err", err)
		return
	}
	slog.ErrorContext(ctx, "job runner: the queue could not be written, trying again later", "job", jobID, "err", err)
	l.mu.Lock()
	l.unwritten[jobID] = entry
	l.mu.Unlock()
	l.later()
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
	delete(l.unwritten, jobID)
}

func (l *ledger) settled() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.unwritten) == 0 {
		l.pause = 0
	}
}

func (l *ledger) later() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.timer != nil {
		return
	}
	l.pause = min(max(2*l.pause, firstPause), longestPause)
	l.timer = time.AfterFunc(l.pause, l.passed)
}

func (l *ledger) passed() {
	l.mu.Lock()
	l.timer = nil
	l.mu.Unlock()
	l.hurry()
	l.wake()
}

func (l *ledger) hurry() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.isDue = true
}

func (l *ledger) takeDue() map[string]func(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.isDue {
		return nil
	}
	l.isDue = false
	return maps.Clone(l.unwritten)
}

func (l *ledger) retry(
	ctx context.Context,
) {
	for jobID, entry := range l.takeDue() {
		l.write(ctx, jobID, entry)
	}
}

func (l *ledger) holds(
	jobID string,
) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, held := l.unwritten[jobID]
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
