package bracket

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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

	switch method {
	case domain.MethodUpdate:
		_, err = u.executeUpdate(ctx, ns, vars)
		return err
	case domain.MethodExecute:
		return u.services.RunWithServices(ctx, ns, vars)
	default:
		return u.runtime.BeginExecution(ctx, ns, method, vars)
	}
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
	if err := u.requireNothingBeside(ctx, ns); err != nil {
		return fmt.Errorf("reset: %w", err)
	}
	if err := u.runtime.Forget(ctx, ns); err != nil {
		return fmt.Errorf("reset: %w", err)
	}
	u.targets.Take(ns)
	u.services.StopUnneeded(ctx)
	return nil
}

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

	state, err := u.stateToUpdate(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	if state != domain.ArrowStateReady &&
		state != domain.ArrowStateOutdated &&
		state != domain.ArrowStateRunning {
		err = u.runtime.BeginExecution(ctx, ns, domain.MethodUpdate, vars)
		return err == nil, err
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

	target, err := u.arrow.FetchTarget(ctx, ns, *available)
	if err != nil {
		u.rejudge(ctx, ns)
		return false, fmt.Errorf("update: %w", err)
	}
	err = u.runtime.CheckUpdate(ctx, target.Arrow, vars)
	if err != nil {
		return false, fmt.Errorf("update: %w", err)
	}
	err = u.deps.StopIfRunning(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("update: stop: %w", err)
	}
	err = u.runtime.SettlePorts(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("update: close the ports: %w", err)
	}
	err = u.stageAndBegin(ctx, ns, current, target, vars)
	return err == nil, err
}

func (u *updater) stateToUpdate(
	ctx context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	if err := u.requireNothingBeside(ctx, ns); err != nil {
		return "", err
	}
	state, err := u.runtime.GetState(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("get state: %w", err)
	}
	return state, nil
}

func (u *updater) requireNothingBeside(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := u.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime: %w", err)
	}
	if rt != nil && rt.SideRun != nil {
		return apperrors.NewMethodRunning(rt.SideRun.Method)
	}
	return nil
}

func (u *updater) stageAndBegin(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	target manifest.Fetched,
	vars map[string]string,
) error {
	staged, err := u.arrow.StageTarget(ctx, ns, target)
	if err == nil {
		err = u.deps.SyncTargetDeps(ctx, ns, current, staged)
	}
	if err != nil {
		u.settler.RestoreAbandoned(ctx, ns)
		return fmt.Errorf("update: %w", err)
	}
	return u.begin(ctx, ns, target.Release, vars)
}

func (u *updater) begin(
	ctx context.Context,
	ns domain.Namespace,
	release domain.Available,
	vars map[string]string,
) error {
	undo := u.targets.Put(ns, release)
	err := u.runtime.BeginUpdate(ctx, ns, vars, release.Ref)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil && u.updateBegan(ctx, ns) {
		return err
	}
	undo()
	u.settler.RestoreAbandoned(ctx, ns)
	return err
}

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

	waiting := true
	for waiting && u.settler.Settling(ns) {
		waiting = tick.Pause(graceCtx, settlePoll)
	}
	return !u.settler.Settling(ns)
}
