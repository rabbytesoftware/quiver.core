package bracket

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

// restoreTimeout bounds reading a row back after its caller gave up, which
// must happen even then.
const restoreTimeout = 30 * time.Second

// Updater opens update brackets and runs the verbs that go through one.
type Updater interface {
	Execute(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	// Update updates ns to what is ahead of it and reports whether an update
	// started: false when nothing is newer, an idempotent no-op no runtime
	// event will follow.
	Update(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (bool, error)
	// Reset forgets the runtime aggregate, clearing a runtime stuck in a
	// transient state, and the target an update of it remembered. The
	// catalog entry is left intact so the arrow can be re-installed.
	Reset(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type updater struct {
	arrow    Arrow
	runtime  Runtime
	targets  Targets
	settler  Settler
	deps     Deps
	services Services
}

func NewUpdater(
	arrow Arrow,
	runtime Runtime,
	targets Targets,
	settler Settler,
	deps Deps,
	services Services,
) Updater {
	return &updater{
		arrow:    arrow,
		runtime:  runtime,
		targets:  targets,
		settler:  settler,
		deps:     deps,
		services: services,
	}
}

func (u *updater) Execute(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	ns, err := u.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return fmt.Errorf("execute: %w", err)
	}

	if method == domain.MethodUpdate {
		_, err := u.executeUpdate(ctx, ns, vars)
		return err
	}
	if method == domain.MethodExecute {
		return u.services.RunWithServices(ctx, ns, vars)
	}
	return u.runtime.BeginExecution(ctx, ns, method, vars)
}

func (u *updater) Update(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	ns, err := u.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	return u.executeUpdate(ctx, ns, vars)
}

func (u *updater) Reset(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := u.runtime.Forget(ctx, ns); err != nil {
		return fmt.Errorf("reset: %w", err)
	}
	u.targets.Take(ns)
	u.services.StopUnneeded(ctx)
	return nil
}

// executeUpdate opens the update bracket: it re-resolves what is ahead of
// the row, stops it if it runs, stages the target's manifest so the target's
// own update steps run, installs any dependency the target gained, and
// begins the update, reporting whether it started one. The update's end
// closes the bracket. Brackets of one row are serialized up to BeginUpdate,
// so a second one finds the first running instead of staging its own target
// under it, and one that arrives while the first is still settling (its
// commit or restore not landed yet) is refused rather than running the steps
// again.
func (u *updater) executeUpdate(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	closeBracket, err := u.targets.Open(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	defer closeBracket()
	if !u.awaitSettled(ctx, ns) {
		return false, fmt.Errorf("update: previous update of %s not settled: %w", ns, apperrors.ErrStateViolation)
	}

	state, err := u.runtime.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("execute: get state: %w", err)
	}
	if state != domain.ArrowStateReady &&
		state != domain.ArrowStateOutdated &&
		state != domain.ArrowStateRunning {
		if err := u.runtime.BeginExecution(ctx, ns, domain.MethodUpdate, vars); err != nil {
			return false, err
		}
		return true, nil
	}

	current, err := u.arrow.Get(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("update: get current: %w", err)
	}
	available, err := u.arrow.CheckAvailable(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	if available == nil {
		return false, nil
	}

	target, err := u.prepared(ctx, ns, *available, vars)
	if err != nil {
		return false, err
	}
	if err := u.stopAndBegin(ctx, ns, current, target, vars); err != nil {
		return false, err
	}
	return true, nil
}

func (u *updater) prepared(
	ctx context.Context,
	ns domain.Namespace,
	available domain.Available,
	vars map[string]string,
) (manifest.Fetched, error) {
	target, err := u.arrow.FetchTarget(ctx, ns, available)
	if err != nil {
		u.rejudge(ctx, ns)
		return manifest.Fetched{}, fmt.Errorf("update: %w", err)
	}
	order := domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodUpdate, Variables: vars, Manifest: target.Arrow}
	if err := u.runtime.Prepare(ctx, order); err != nil {
		return manifest.Fetched{}, fmt.Errorf("update: %w", err)
	}
	return target, nil
}

func (u *updater) stopAndBegin(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	target manifest.Fetched,
	vars map[string]string,
) error {
	if err := u.deps.StopIfRunning(ctx, ns); err != nil {
		return fmt.Errorf("update: stop: %w", err)
	}
	if err := u.runtime.SettlePorts(ctx, ns); err != nil {
		return fmt.Errorf("update: close the ports: %w", err)
	}
	return u.stageAndBegin(ctx, ns, current, target, vars)
}

// stageAndBegin stages the target's manifest, syncs the dependencies it
// changes and begins its update. Anything that fails once the target is
// staged restores the installed release's manifest before returning: no run
// began, so nothing would ever end to restore it, and the next install would
// run the target's recipe for the installed ${REF}.
func (u *updater) stageAndBegin(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	target manifest.Fetched,
	vars map[string]string,
) error {
	began, err := u.tryStaged(ctx, ns, current, target, vars)
	if !began {
		u.settler.RestoreAbandoned(ctx, ns)
	}
	return err
}

func (u *updater) tryStaged(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	target manifest.Fetched,
	vars map[string]string,
) (bool, error) {
	staged, err := u.arrow.StageTarget(ctx, ns, target)
	if err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	if err := u.deps.SyncTargetDeps(ctx, ns, current, staged); err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	undo := u.targets.Put(ns, target.Release)
	err = u.runtime.BeginUpdate(ctx, ns, vars, target.Release.Ref)
	if err == nil || ctx.Err() != nil && u.updateBegan(ctx, ns) {
		return true, err
	}
	undo()
	return false, err
}

// rejudge checks ns again after its target could not be staged: a target the
// fetch found empty is recorded so, and stops being offered.
func (u *updater) rejudge(
	ctx context.Context,
	ns domain.Namespace,
) {
	if _, err := u.arrow.CheckAvailable(ctx, ns); err != nil {
		slog.WarnContext(ctx, "update: judge the target again", "ns", ns, "err", err)
	}
}

// updateBegan reports, after the caller gave up during BeginUpdate, whether
// the update was accepted anyway: the runtime reads updating, or the run
// already ended and its end took the remembered target. A run that began owns
// the outcome, and its end settles the row.
func (u *updater) updateBegan(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	if !u.targets.Pending(ns) {
		return true
	}
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
	defer cancel()
	state, err := u.runtime.GetState(readCtx, ns)
	return err == nil && state == domain.ArrowStateUpdating
}

const (
	settleGrace = time.Second
	settlePoll  = 10 * time.Millisecond
)

func (u *updater) awaitSettled(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	if !u.settler.Settling(ns) {
		return true
	}
	graceCtx, cancel := context.WithTimeout(ctx, settleGrace)
	defer cancel()
	tick := time.NewTicker(settlePoll)
	defer tick.Stop()

	waiting := true
	for waiting && u.settler.Settling(ns) {
		waiting = awaitTick(graceCtx, tick.C)
	}
	return !u.settler.Settling(ns)
}

func awaitTick(
	ctx context.Context,
	tick <-chan time.Time,
) bool {
	select {
	case <-ctx.Done():
		return false
	case <-tick:
		return true
	}
}
