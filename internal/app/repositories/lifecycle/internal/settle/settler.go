package settle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	commitTimeout  = 2 * time.Minute
	restoreTimeout = 30 * time.Second
)

type Settler interface {
	Concluding
	Retiring

	Settling(
		ns domain.Namespace,
	) bool
	HoldBadge(
		ns domain.Namespace,
	) bool
	OnUpdateEnded(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)
	RestoreAbandoned(
		ctx context.Context,
		ns domain.Namespace,
	)
	Adopted(
		arrow domain.Namespace,
		commit string,
	)
	Answered()
	IsDecided(
		ns domain.Namespace,
	) bool
	IsAdopted(
		ns domain.Namespace,
	) bool
	Leave()
}

type settler struct {
	arrow         Arrow
	runtime       Runtime
	targets       Targets
	commits       Commits
	deps          TargetDeps
	manifests     Manifests
	holds         *badgeHolds
	results       *outcomes
	commitTimeout time.Duration
	handover      *handover
}

func New(
	arrow Arrow,
	runtime Runtime,
	targets Targets,
	commits Commits,
	deps TargetDeps,
	manifests Manifests,
	opts ...Option,
) Settler {
	s := &settler{
		arrow:         arrow,
		runtime:       runtime,
		targets:       targets,
		commits:       commits,
		deps:          deps,
		manifests:     manifests,
		holds:         &badgeHolds{dirty: map[domain.Namespace]bool{}},
		results:       &outcomes{listeners: map[domain.Namespace]chan error{}},
		commitTimeout: commitTimeout,
		handover:      newHandover(),
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

func (s *settler) Settling(
	ns domain.Namespace,
) bool {
	return s.targets.Pending(ns) || s.commits.InFlight(ns)
}

func (s *settler) HoldBadge(
	ns domain.Namespace,
) bool {
	s.holds.mu.Lock()
	defer s.holds.mu.Unlock()
	if !s.Settling(ns) {
		return false
	}
	s.holds.dirty[ns] = true
	return true
}

func (s *settler) RestoreAbandoned(
	ctx context.Context,
	ns domain.Namespace,
) {
	if !s.commits.Begin(ns) {
		return
	}
	restoreCtx, cancel := s.commits.Bound(context.WithoutCancel(ctx), restoreTimeout)
	defer cancel()
	defer s.releaseSettled(restoreCtx, ns)
	s.restoreAndRetire(restoreCtx, ns)
}

func (s *settler) RestoreInterrupted(
	ctx context.Context,
	ns domain.Namespace,
) error {
	isRestored, err := s.stageInstalled(ctx, ns)
	if err != nil {
		return err
	}
	if isRestored {
		s.retireAfterRestore(ctx, ns)
		s.forgetInstalled(ctx, ns)
	}
	return s.reconciled(ctx, ns)
}

func (s *settler) Outcome(
	ns domain.Namespace,
) (<-chan error, func()) {
	return s.results.listen(ns)
}

func (s *settler) OnUpdateEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	admitted := s.commits.Begin(rt.Ref)
	target, recorded := s.targets.Take(rt.Ref)
	if !admitted {
		slog.WarnContext(ctx, "update: shutting down; the row stays outdated until its next update", "ns", rt.Ref)
		return
	}

	go s.settle(context.WithoutCancel(ctx), rt, target, recorded)
}

func (s *settler) settle(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	target domain.Available,
	recorded bool,
) {
	settleCtx, cancel := s.commits.Bound(ctx, s.commitTimeout)
	defer cancel()
	if s.isHandedOver(settleCtx, rt) {
		slog.InfoContext(ctx, "update: the build that runs next says whether it took", "ns", rt.Ref, "ref", target.Ref)
		s.releaseSettled(settleCtx, rt.Ref)
		return
	}
	outcome := s.settleUpdate(settleCtx, rt, target, recorded)
	s.releaseSettled(settleCtx, rt.Ref)
	s.results.publish(rt.Ref, outcome)
}

func (s *settler) isHandedOver(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) bool {
	return s.handover.isOf(rt.Ref) && rt.LastReturn.Succeeded() && s.handover.hasBegun(ctx)
}

// releaseSettled re-derives ns's badge from the row and lets the row go. A
// check held before a reconcile is covered by it, since the reconcile reads
// the row afterwards; only a check held while the reconcile ran may have
// recorded something it did not read, and only then is it run again. Once
// the row is released, checks sync the badge themselves.
func (s *settler) releaseSettled(
	ctx context.Context,
	ns domain.Namespace,
) {
	for {
		s.holds.mu.Lock()
		delete(s.holds.dirty, ns)
		s.holds.mu.Unlock()

		s.reconcileBadge(ctx, ns)

		s.holds.mu.Lock()
		if !s.holds.dirty[ns] {
			s.commits.Done(ns)
			s.holds.mu.Unlock()
			return
		}
		s.holds.mu.Unlock()
	}
}

func (s *settler) settleUpdate(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	target domain.Available,
	recorded bool,
) error {
	failure := s.failureOf(rt)
	if !recorded {
		slog.WarnContext(ctx, "update: no target recorded for a finished update", "ns", rt.Ref, "failure", failure)
		return failure
	}
	if failure == nil {
		failure = s.commitUpdate(ctx, rt.Ref, target)
	}
	if failure == nil {
		s.forgetInstalled(ctx, rt.Ref)
	}
	closingCtx, cancel, ok := s.afterSettle(ctx)
	if !ok {
		return failure
	}
	defer cancel()
	if failure != nil {
		s.restoreAndRetire(closingCtx, rt.Ref)
		return failure
	}
	s.retireAfterCommit(closingCtx, rt.Ref)
	return nil
}

func (s *settler) restoreAndRetire(
	ctx context.Context,
	ns domain.Namespace,
) {
	isRestored, err := s.stageInstalled(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "update: restore the installed manifest", "ns", ns, "err", err)
	}
	if !isRestored {
		return
	}
	s.retireAfterRestore(ctx, ns)
	s.forgetInstalled(ctx, ns)
}

func (s *settler) failureOf(
	rt domainRuntime.ArrowRuntime,
) error {
	if !rt.LastReturn.Succeeded() {
		return fmt.Errorf("update of %s: %w", rt.Ref, apperrors.ErrStepFailed)
	}
	if s.handover.isOf(rt.Ref) {
		return fmt.Errorf("update of %s: nothing took over within %s: %w", rt.Ref, handoverTimeout, apperrors.ErrInterrupted)
	}
	return nil
}

// afterSettle gives the writes that close a settling their own context once
// the settling's ran out: a commit that timed out still restores the row and
// reconciles its badge. That context is bounded like a commit's, so a drain
// that gives up aborts it too, and a settling a shutdown drain aborted writes
// nothing: the stores are about to close.
func (s *settler) afterSettle(
	ctx context.Context,
) (context.Context, context.CancelFunc, bool) {
	if ctx.Err() == nil {
		return ctx, func() {}, true
	}
	if s.commits.IsDraining() {
		return nil, nil, false
	}
	fresh, cancel := s.commits.Bound(context.WithoutCancel(ctx), restoreTimeout)
	return fresh, cancel, true
}

func (s *settler) commitUpdate(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) error {
	moved := s.targetMoved(ctx, ns, target)
	if ctx.Err() != nil {
		return fmt.Errorf("update: record the target of %s: %w", ns, ctx.Err())
	}
	if moved {
		slog.WarnContext(ctx, "update: target moved during update",
			"ns", ns, "ref", target.Ref, "commit", target.Commit)
		return fmt.Errorf("update of %s to %s: %w", ns, target.Ref, apperrors.ErrReleaseMoved)
	}

	if err := s.arrow.Advance(ctx, ns, target, s.manifests.Target(ns, target)); err != nil {
		slog.ErrorContext(ctx, "update: advance", "ns", ns, "err", err)
		return fmt.Errorf("update: advance %s: %w", ns, err)
	}
	return nil
}

func (s *settler) targetMoved(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) bool {
	unmoved, err := s.arrow.TargetUnmoved(ctx, ns, target)
	if err != nil {
		slog.WarnContext(ctx, "update: is the target still the same, recording the one that ran",
			"ns", ns, "ref", target.Ref, "commit", target.Commit, "err", err)
		return false
	}
	return !unmoved
}

func (s *settler) Record(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) error {
	row, err := s.arrow.Get(ctx, ns)
	if err != nil {
		return fmt.Errorf("update: read %s to record its version: %w", ns, err)
	}
	if s.handover.isOf(ns) && s.handover.runs() != target.Commit {
		return s.recordInterrupted(ctx, row, target)
	}
	if row.Resolved.Commit != target.Commit {
		err = s.arrow.Advance(ctx, ns, target, s.manifests.Target(ns, target))
	}
	if err != nil {
		return fmt.Errorf("update: advance %s: %w", ns, err)
	}
	s.retireAfterCommit(ctx, ns)
	s.forgetInstalled(ctx, ns)
	return s.reconciled(ctx, ns)
}

func (s *settler) recordInterrupted(
	ctx context.Context,
	row *domain.Arrow,
	target domain.Available,
) error {
	isRestored, err := s.stageInstalled(ctx, row.Namespace)
	if err != nil {
		return err
	}
	isBack := row.Resolved.Commit == s.handover.runs()
	if isBack && isRestored {
		s.retireAfterRestore(ctx, row.Namespace)
	}
	if isBack {
		s.forgetInstalled(ctx, row.Namespace)
	}
	if err := s.reconciled(ctx, row.Namespace); err != nil {
		return err
	}
	return fmt.Errorf("update of %s: %s runs and not %s: %w", row.Namespace, s.handover.runs(), target.Commit, apperrors.ErrInterrupted)
}

func (s *settler) Adopted(
	arrow domain.Namespace,
	commit string,
) {
	s.handover.adopted(arrow, commit)
}

func (s *settler) Answered() {
	s.handover.answer()
}

func (s *settler) IsDecided(
	ns domain.Namespace,
) bool {
	return s.handover.isDecided(ns)
}

func (s *settler) IsAdopted(
	ns domain.Namespace,
) bool {
	return s.handover.isOf(ns)
}

func (s *settler) Leave() {
	s.handover.leave()
}

func (s *settler) reconciled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := s.runtime.ReconcileVersionBadge(ctx, ns); err != nil {
		return fmt.Errorf("update: reconcile the badge of %s: %w", ns, err)
	}
	return nil
}

// reconcileBadge lands the runtime badge on the row as the settled update
// left it: Ready once nothing is available, Outdated while the row still
// has something ahead (a newer release recorded during the update, or a
// target that was not stamped). See afterSettle for a settling that ran out.
func (s *settler) reconcileBadge(
	ctx context.Context,
	ns domain.Namespace,
) {
	ctx, cancel, ok := s.afterSettle(ctx)
	if !ok {
		return
	}
	defer cancel()
	if err := s.runtime.ReconcileVersionBadge(ctx, ns); err != nil {
		slog.ErrorContext(ctx, "update: reconcile version badge", "ns", ns, "err", err)
	}
}

func (s *settler) stageInstalled(
	ctx context.Context,
	ns domain.Namespace,
) (isRestored bool, err error) {
	row, err := s.arrow.Get(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) {
		s.forgetInstalled(ctx, ns)
	}
	if err != nil {
		return false, fmt.Errorf("read %s to restore its installed manifest: %w", ns, err)
	}
	installed := s.manifests.Installed(ns, domain.Available{Ref: row.Resolved.Ref, Commit: row.Resolved.Commit})
	if installed == nil {
		return false, nil
	}
	if _, err := s.arrow.StageTarget(ctx, ns, *installed); err != nil {
		return false, fmt.Errorf("restore the installed manifest of %s: %w", ns, err)
	}
	return true, nil
}

func (s *settler) forgetInstalled(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := s.manifests.ForgetInstalled(ns); err != nil {
		slog.WarnContext(ctx, "update: delete the manifest kept for a restore", "ns", ns, "err", err)
	}
}
