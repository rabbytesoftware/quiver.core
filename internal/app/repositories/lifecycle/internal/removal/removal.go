package removal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const drainShare = 2

type Removal struct {
	states      States
	stopper     Stopper
	uninstaller Uninstaller
	kinship     Kinship
	turns       Turns
	withdraw    RowFn
	mayWait     RowFn
	running     shutdown.Group
}

func New(
	states States,
	stopper Stopper,
	uninstaller Uninstaller,
	kinship Kinship,
	turns Turns,
	withdraw RowFn,
	mayWait RowFn,
) *Removal {
	return &Removal{
		states: states, stopper: stopper, uninstaller: uninstaller, kinship: kinship,
		turns: turns, withdraw: withdraw, mayWait: mayWait, running: shutdown.NewGroup(),
	}
}

func (r *Removal) RemoveWithParent(
	ctx context.Context,
	parent domain.Namespace,
	mayGo func(
		ctx context.Context,
	) error,
	leave func(
		ctx context.Context,
	) error,
) error {
	if err := mayGo(ctx); err != nil {
		return err
	}
	if err := r.mayWait(ctx, parent); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	take, err := r.turnOf(ctx, parent)
	if err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	outcome := make(chan error, 1)
	isAdmitted := r.running.Go(context.WithoutCancel(ctx), func(ctx context.Context) {
		outcome <- r.removeInTurn(ctx, parent, take, mayGo, leave)
	})
	if !isAdmitted {
		return fmt.Errorf("remove %s with its extensions: %w", parent, apperrors.ErrInterrupted)
	}
	select {
	case err := <-outcome:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Removal) turnOf(
	ctx context.Context,
	parent domain.Namespace,
) (take TakeFn, err error) {
	linked, err := r.kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return nil, fmt.Errorf("read the extensions of %s: %w", parent, err)
	}
	done, holder, busy := r.turns.TakeToUninstall(parent)
	if busy == nil {
		return handOver(done), nil
	}
	isOfAnotherVersion := holder != parent && holder.BareNamespace() == parent.BareNamespace()
	if isOfAnotherVersion && len(linked) == 0 {
		return handOver(leaveNothing), nil
	}
	isOfFamily := holder == parent || slices.Contains(linked, holder)
	if !isOfFamily || isLeaving(busy) || r.mayWait(ctx, holder) != nil {
		return nil, busy
	}
	return func(ctx context.Context, parent domain.Namespace) (func(), error) {
		return r.takeFrom(ctx, parent, holder)
	}, nil
}

func leaveNothing() {}

func handOver(
	done func(),
) TakeFn {
	return func(context.Context, domain.Namespace) (func(), error) { return done, nil }
}

func isLeaving(
	busy error,
) bool {
	held, ok := errors.AsType[*apperrors.FamilyBusyError](busy)
	return ok && held.IsLeaving()
}

func (r *Removal) takeFrom(
	ctx context.Context,
	parent domain.Namespace,
	holder domain.Namespace,
) (done func(), err error) {
	if err := r.cancelFamily(ctx, parent, holder); err != nil {
		return nil, err
	}
	return r.turns.AwaitToUninstall(ctx, parent)
}

func (r *Removal) cancelFamily(
	ctx context.Context,
	parent domain.Namespace,
	holder domain.Namespace,
) error {
	linked, err := r.kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return fmt.Errorf("remove the extensions of %s: %w", parent, err)
	}
	if _, err := r.removable(ctx, linked, append(slices.Clone(linked), parent), nil); err != nil {
		return err
	}
	if err := r.withdraw(ctx, holder); err != nil {
		return fmt.Errorf("uninstall: cancel the job of %s: %w", holder, err)
	}
	return r.cancelJobs(ctx, parent, linked, nil)
}

func (r *Removal) RetireUnneeded(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) bool,
	leave func(
		ctx context.Context,
	) error,
) {
	isAdmitted := r.running.Go(context.WithoutCancel(ctx), func(ctx context.Context) {
		r.retireInTurn(ctx, ns, isUnneeded, leave)
	})
	if !isAdmitted {
		slog.InfoContext(ctx, "retire a dependency: the shutdown came first", "ns", ns)
	}
}

func (r *Removal) retireInTurn(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) bool,
	leave func(
		ctx context.Context,
	) error,
) {
	done, err := r.turns.AwaitToUninstall(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "retire a dependency: it stays", "ns", ns, "err", err)
		return
	}
	defer done()
	if !isUnneeded(ctx) {
		return
	}
	if err := leave(ctx); err != nil {
		slog.WarnContext(ctx, "retire a dependency: uninstall", "ns", ns, "err", err)
	}
}

func (r *Removal) Drain(
	ctx context.Context,
) error {
	waiting, cancel := shutdown.Share(ctx, drainShare)
	defer cancel()
	err := r.running.Wait(waiting)
	if err == nil {
		return nil
	}
	if stopErr := r.running.Stop(ctx); stopErr != nil {
		err = stopErr
	}
	return fmt.Errorf("drain the removal of extensions: %w", err)
}

func (r *Removal) removeInTurn(
	ctx context.Context,
	parent domain.Namespace,
	take TakeFn,
	mayGo func(
		ctx context.Context,
	) error,
	leave func(
		ctx context.Context,
	) error,
) error {
	done, err := take(ctx, parent)
	if err != nil {
		return err
	}
	defer done()
	removed, err := r.removeExtensions(ctx, parent, mayGo)
	if err == nil {
		err = leave(ctx)
	}
	return afterRemoving(parent, removed, err)
}

func afterRemoving(
	parent domain.Namespace,
	removed []domain.Namespace,
	refusal error,
) error {
	_, isNamed := errors.AsType[*RemovalError](refusal)
	if refusal == nil || isNamed || len(removed) == 0 {
		return refusal
	}
	return &RemovalError{refused: parent, removed: removed, cause: refusal}
}

func (r *Removal) removeExtensions(
	ctx context.Context,
	parent domain.Namespace,
	mayGo func(
		ctx context.Context,
	) error,
) (removed []domain.Namespace, err error) {
	for {
		if err := mayGo(ctx); err != nil {
			return removed, err
		}
		next, remains, err := r.nextOf(ctx, parent, removed)
		if err != nil || !remains {
			return removed, err
		}
		if err := r.uninstall(ctx, next); err != nil {
			return removed, &RemovalError{refused: next, removed: removed, cause: err}
		}
		removed = append(removed, next)
	}
}

func (r *Removal) nextOf(
	ctx context.Context,
	parent domain.Namespace,
	removed []domain.Namespace,
) (next domain.Namespace, remains bool, err error) {
	linked, err := r.kinship.ExtensionsOf(ctx, parent)
	if err != nil {
		return "", false, fmt.Errorf("remove the extensions of %s: %w", parent, err)
	}
	family := append(slices.Clone(linked), parent)
	if _, err := r.removable(ctx, linked, family, removed); err != nil {
		return "", false, err
	}
	if err := r.cancelJobs(ctx, parent, linked, removed); err != nil {
		return "", false, err
	}
	installed, err := r.removable(ctx, linked, family, removed)
	if err != nil || len(installed) == 0 {
		return "", false, err
	}
	next, err = r.freeOne(ctx, installed)
	return next, err == nil, err
}

func (r *Removal) removable(
	ctx context.Context,
	linked []domain.Namespace,
	family []domain.Namespace,
	removed []domain.Namespace,
) ([]domain.Namespace, error) {
	installed, err := r.installedOf(ctx, linked)
	if err != nil {
		return nil, err
	}
	for _, extension := range installed {
		if err := r.requireUnneeded(ctx, extension, family, removed); err != nil {
			return nil, err
		}
	}
	return installed, nil
}

func (r *Removal) requireUnneeded(
	ctx context.Context,
	extension domain.Namespace,
	family []domain.Namespace,
	removed []domain.Namespace,
) error {
	others, err := r.neededBy(ctx, extension, func(ns domain.Namespace) bool { return !slices.Contains(family, ns) })
	if err != nil || len(others) == 0 {
		return err
	}
	cause := apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, others)
	return &RemovalError{refused: extension, removed: removed, cause: cause}
}

func (r *Removal) neededBy(
	ctx context.Context,
	extension domain.Namespace,
	counts func(
		ns domain.Namespace,
	) bool,
) ([]domain.Namespace, error) {
	dependents, err := r.kinship.GetDependents(ctx, extension)
	if err != nil {
		return nil, fmt.Errorf("who needs %s: %w", extension, err)
	}
	return slices.DeleteFunc(slices.Clone(dependents), func(ns domain.Namespace) bool { return !counts(ns) }), nil
}

func (r *Removal) freeOne(
	ctx context.Context,
	installed []domain.Namespace,
) (domain.Namespace, error) {
	isInstalled := func(ns domain.Namespace) bool { return slices.Contains(installed, ns) }
	for _, extension := range installed {
		needing, err := r.neededBy(ctx, extension, isInstalled)
		if err != nil {
			return "", err
		}
		if len(needing) == 0 {
			return extension, nil
		}
	}
	return installed[0], nil
}

func (r *Removal) installedOf(
	ctx context.Context,
	linked []domain.Namespace,
) ([]domain.Namespace, error) {
	installed := make([]domain.Namespace, 0, len(linked))
	for _, extension := range linked {
		state, err := r.states.GetState(ctx, extension)
		if err != nil {
			return nil, fmt.Errorf("get state of %s: %w", extension, err)
		}
		if !state.IsInstalled() {
			continue
		}
		installed = append(installed, extension)
	}
	return installed, nil
}

func (r *Removal) cancelJobs(
	ctx context.Context,
	parent domain.Namespace,
	linked []domain.Namespace,
	removed []domain.Namespace,
) error {
	if err := r.withdraw(ctx, parent); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	for _, extension := range linked {
		if err := r.withdraw(ctx, extension); err != nil {
			return &RemovalError{refused: extension, removed: removed, cause: err}
		}
	}
	return nil
}

func (r *Removal) uninstall(
	ctx context.Context,
	extension domain.Namespace,
) error {
	if err := r.stop(ctx, extension); err != nil {
		return err
	}
	refused := r.uninstaller.BeginUninstall(ctx, extension, nil)
	if refused != nil && !r.hasLeft(ctx, extension) {
		return refused
	}
	if err := r.uninstaller.AwaitUninstalled(ctx, extension); err != nil {
		return err
	}
	rt, err := r.states.GetRuntime(ctx, extension)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", extension, err)
	}
	if rt == nil || !rt.State.IsInstalled() {
		return nil
	}
	return newStepError(rt.LastReturn)
}

func (r *Removal) stop(
	ctx context.Context,
	extension domain.Namespace,
) error {
	state, err := r.states.GetState(ctx, extension)
	if err != nil {
		return fmt.Errorf("get state of %s: %w", extension, err)
	}
	if !isUp(state) && !isEnding(state) {
		return nil
	}
	if isUp(state) {
		err = r.stopper.BeginStop(ctx, extension)
	}
	if err != nil && r.isStillUp(ctx, extension) {
		return err
	}
	if err := r.stopper.AwaitStopped(ctx, extension); err != nil {
		return err
	}
	return r.requireStopped(ctx, extension)
}

func isUp(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateRunning || state == domain.ArrowStateDetached
}

func isEnding(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateStopping || state == domain.ArrowStateDraining
}

func (r *Removal) isStillUp(
	ctx context.Context,
	extension domain.Namespace,
) bool {
	state, err := r.states.GetState(ctx, extension)
	return err != nil || isUp(state)
}

func (r *Removal) requireStopped(
	ctx context.Context,
	extension domain.Namespace,
) error {
	rt, err := r.states.GetRuntime(ctx, extension)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", extension, err)
	}
	if rt == nil || rt.LastReturn == nil || rt.LastReturn.Method != domain.MethodStop || rt.LastReturn.Succeeded() {
		return nil
	}
	return newStepError(rt.LastReturn)
}

func (r *Removal) hasLeft(
	ctx context.Context,
	extension domain.Namespace,
) bool {
	state, err := r.states.GetState(ctx, extension)
	return err == nil && (state == domain.ArrowStateUninstalling || !state.IsInstalled())
}
