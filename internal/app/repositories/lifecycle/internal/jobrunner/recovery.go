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

type recovery struct {
	ledger     *ledger
	queue      Queue
	runtime    Runtime
	performers map[downloadjob.Verb]Performer
	holding    Holding
	lives      func(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error)
	conclusion conclusion.Conclusion
	carrier    *carrier
	gate       *gate.Gate
	unrestored []domain.Namespace
	done       bool

	mu        sync.Mutex
	listens   bool
	postponed []downloadjob.Job
	waiting   map[string]downloadjob.Job
	turns     map[string]func()
}

func newRecovery(
	ledger *ledger,
	queue Queue,
	runtime Runtime,
	performers map[downloadjob.Verb]Performer,
	holding Holding,
	lives func(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error),
	ending conclusion.Conclusion,
	carrier *carrier,
	entrance *gate.Gate,
) *recovery {
	return &recovery{
		ledger:     ledger,
		queue:      queue,
		runtime:    runtime,
		performers: performers,
		holding:    holding,
		lives:      lives,
		conclusion: ending,
		carrier:    carrier,
		gate:       entrance,
		waiting:    map[string]downloadjob.Job{},
		turns:      map[string]func(){},
	}
}

func (r *recovery) recover(
	ctx context.Context,
	queue downloadjob.Queue,
) {
	r.done = true
	r.restoreLeft(ctx, queue)
	holdsNames := func(job downloadjob.Job) bool { return job.SwitchTo != "" }
	unfinished := slices.DeleteFunc(slices.Clone(queue.Jobs), func(job downloadjob.Job) bool { return job.Stage.Finished() })
	for _, job := range slices.DeleteFunc(slices.Clone(unfinished), holdsNames) {
		r.recoverJob(ctx, job)
	}
	for _, job := range unfinished {
		if !holdsNames(job) {
			continue
		}
		r.recoverJob(ctx, job)
	}
}

func (r *recovery) restoreLeft(
	ctx context.Context,
	queue downloadjob.Queue,
) {
	for _, ns := range r.holding.Unrestored() {
		job, found := queue.Unfinished(ns)
		if found && job.Stage == downloadjob.StageInstalling {
			continue
		}
		r.restoreOnce(ctx, ns)
	}
}

func (r *recovery) restoreOnce(
	ctx context.Context,
	ns domain.Namespace,
) {
	rt, err := r.runtime.GetRuntime(ctx, ns)
	if err == nil && isBeingChanged(rt) {
		r.unrestored = append(r.unrestored, ns)
		return
	}
	if err == nil || errors.Is(err, apperrors.ErrStateUnreadable) {
		err = r.restoreUpdate(ctx, ns)
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: what was installed could not be restored, trying again at the next start",
			"ns", ns, "err", err)
	}
}

func (r *recovery) restoreWaiting(
	ctx context.Context,
) (hasRestored bool) {
	unrestored := r.unrestored
	r.unrestored = nil
	for _, ns := range unrestored {
		r.restoreOnce(ctx, ns)
	}
	return len(r.unrestored) < len(unrestored)
}

func (r *recovery) recoverJob(
	ctx context.Context,
	job downloadjob.Job,
) {
	if r.performers[job.Verb] == nil || !job.Stage.Known() {
		r.ledger.fail(ctx, job, fmt.Errorf("a %q job at %q is not one this version knows", job.Verb, job.Stage))
		return
	}
	switch job.Stage {
	case downloadjob.StageDownloading:
		r.write(ctx, job, r.queueAgain)
	case downloadjob.StageInstalling:
		r.concludeOrPostpone(ctx, job)
	case downloadjob.StageQueued, downloadjob.StageDone, downloadjob.StageFailed, downloadjob.StageCancelled:
	}
}

func (r *recovery) write(
	ctx context.Context,
	job downloadjob.Job,
	entry func(
		ctx context.Context,
		job downloadjob.Job,
	) error,
) {
	r.ledger.write(ctx, job.ID, func(ctx context.Context) error { return entry(ctx, job) })
}

func (r *recovery) queueAgain(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return r.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageQueued)
}

func (r *recovery) concludeOrPostpone(
	ctx context.Context,
	job downloadjob.Job,
) {
	switcher, waits := r.performers[job.Verb].(Switcher)
	if !waits {
		r.write(ctx, job, r.concludeOrAwaitArrival)
		return
	}
	if err := switcher.Hold(ctx, job); err != nil {
		slog.WarnContext(ctx, "job runner: hold the names of a job", "job", job.ID, "ns", job.Namespace, "err", err)
	}
	r.write(ctx, job, r.recordSteps)
	if r.postpone(job) {
		return
	}
	r.write(ctx, job, r.recordAndConclude)
}

func (r *recovery) concludeOrAwaitArrival(
	ctx context.Context,
	job downloadjob.Job,
) error {
	arriving, arrives := r.performers[job.Verb].(conclusion.Arriving)
	if !arrives || !r.isCutOff(ctx, job) {
		return r.concludeInTurn(ctx, job)
	}
	err := arriving.Restore(ctx, job)
	if err == nil && r.postpone(job) {
		return nil
	}
	return r.concludeInTurn(ctx, job)
}

func (r *recovery) isCutOff(
	ctx context.Context,
	job downloadjob.Job,
) bool {
	endedWell, err := r.conclusion.EndedWell(ctx, job)
	if err != nil || endedWell {
		return false
	}
	lives, err := r.lives(ctx, job)
	return err == nil && !lives
}

func (r *recovery) postpone(
	job downloadjob.Job,
) (isPostponed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.listens {
		return false
	}
	r.postponed = append(r.postponed, job)
	return true
}

func (r *recovery) listen() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.listens = true
}

func (r *recovery) goOn(
	ctx context.Context,
) {
	for _, job := range r.takePostponed() {
		r.write(ctx, job, r.recordAndConclude)
	}
	for _, job := range r.takeWaiting(ctx) {
		r.write(ctx, job, r.concludeInTurn)
	}
}

func (r *recovery) takePostponed() []downloadjob.Job {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.listens {
		return nil
	}
	postponed := r.postponed
	r.postponed = nil
	return postponed
}

func (r *recovery) takeWaiting(
	ctx context.Context,
) (free []downloadjob.Job) {
	r.mu.Lock()
	waiting := slices.Collect(maps.Values(r.waiting))
	r.mu.Unlock()
	for _, job := range waiting {
		if !r.gate.IsFree(ctx, job) {
			continue
		}
		free = append(free, job)
	}
	return free
}

func (r *recovery) recordAndConclude(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if !r.goesApart(job) {
		return r.concludeInTurn(ctx, job)
	}
	if err := r.recordSteps(ctx, job); err != nil && !errors.Is(err, apperrors.ErrStateUnreadable) {
		return err
	}
	return r.concludeInTurn(ctx, job)
}

func (r *recovery) recordSteps(
	ctx context.Context,
	job downloadjob.Job,
) error {
	isOver, err := r.conclusion.EndedWell(ctx, job)
	if err != nil || !isOver {
		return err
	}
	return r.conclusion.RecordSteps(ctx, job)
}

func (r *recovery) concludeInTurn(
	ctx context.Context,
	job downloadjob.Job,
) error {
	entered, err := r.enter(ctx, job)
	if err != nil || !entered {
		return err
	}
	mayGoOn, err := r.conclude(ctx, job)
	if mayGoOn && !isRefusal(err) {
		return err
	}
	r.leave(job.ID)
	return err
}

func (r *recovery) enter(
	ctx context.Context,
	job downloadjob.Job,
) (entered bool, err error) {
	if r.hasTurn(job.ID) {
		return true, nil
	}
	leave, entered, err := r.gate.Enter(ctx, job)
	if err != nil {
		return false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !entered {
		r.waiting[job.ID] = job
		return false, nil
	}
	delete(r.waiting, job.ID)
	r.turns[job.ID] = leave
	return true, nil
}

func (r *recovery) hasTurn(
	jobID string,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.turns[jobID] != nil
}

func (r *recovery) leave(
	jobID string,
) {
	r.mu.Lock()
	leave := r.turns[jobID]
	delete(r.turns, jobID)
	r.mu.Unlock()
	leave()
}

func (r *recovery) conclude(
	ctx context.Context,
	job downloadjob.Job,
) (mayGoOn bool, err error) {
	mayConclude, err := r.isOver(ctx, job)
	isUnreadable := errors.Is(err, apperrors.ErrStateUnreadable)
	if err != nil && !isUnreadable {
		return true, err
	}
	if !isUnreadable && !mayConclude {
		r.ledger.await(job.ID, func(ctx context.Context) error { return r.concludeInTurn(ctx, job) })
		return true, nil
	}
	if r.goesApart(job) {
		return true, r.concludeApart(ctx, job)
	}
	if isUnreadable {
		return false, r.conclusion.GiveUp(ctx, job, err)
	}
	return false, r.conclusion.Conclude(ctx, job, apperrors.ErrInterrupted)
}

func (r *recovery) isOver(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error) {
	endedWell, err := r.conclusion.EndedWell(ctx, job)
	if err != nil && !errors.Is(err, apperrors.ErrStateUnreadable) {
		return false, err
	}
	if err == nil && endedWell {
		return true, nil
	}
	lives, err := r.lives(ctx, job)
	return !lives, err
}

func (r *recovery) goesApart(
	job downloadjob.Job,
) bool {
	_, switches := r.performers[job.Verb].(Switcher)
	return switches
}

func (r *recovery) concludeApart(
	ctx context.Context,
	job downloadjob.Job,
) error {
	leave := func() { r.leave(job.ID) }
	return r.carrier.spawning(job.ID, thenLeave(leave, func(ctx context.Context) error {
		return r.conclusion.Conclude(ctx, job, apperrors.ErrInterrupted)
	}))(ctx)
}

func (r *recovery) restoreUpdate(
	ctx context.Context,
	ns domain.Namespace,
) error {
	concluder, concludes := r.performers[downloadjob.VerbUpdate].(conclusion.Concluder)
	if !concludes {
		return nil
	}
	return concluder.Restore(ctx, downloadjob.Job{Namespace: ns, Verb: downloadjob.VerbUpdate})
}

func isBeingChanged(
	rt *domainRuntime.ArrowRuntime,
) bool {
	return rt != nil && (rt.State == domain.ArrowStateUpdating || rt.State == domain.ArrowStateUninstalling)
}
