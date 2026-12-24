package extension

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const drainShare = 2

type removal struct {
	runtime  Runtime
	graph    Graph
	withdraw func(ctx context.Context, ns domain.Namespace) error
	running  shutdown.Group
	turns    turn.Turn[domain.Namespace]
}

func newRemoval(
	runtime Runtime,
	graph Graph,
	withdraw func(ctx context.Context, ns domain.Namespace) error,
) *removal {
	return &removal{
		runtime:  runtime,
		graph:    graph,
		withdraw: withdraw,
		running:  shutdown.NewGroup(),
		turns:    turn.New[domain.Namespace](),
	}
}

func (r *removal) RemoveWithParent(
	ctx context.Context,
	parent domain.Namespace,
	mayGo func(ctx context.Context) error,
	leave func(ctx context.Context) error,
) error {
	outcome := make(chan error, 1)
	isAdmitted := r.running.Go(context.WithoutCancel(ctx), func(ctx context.Context) {
		outcome <- r.removeInTurn(ctx, parent, mayGo, leave)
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

func (r *removal) Drain(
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

func (r *removal) removeInTurn(
	ctx context.Context,
	parent domain.Namespace,
	mayGo func(ctx context.Context) error,
	leave func(ctx context.Context) error,
) error {
	done, err := r.turns.Take(ctx, parent)
	if err != nil {
		return fmt.Errorf("wait for the removal of %s: %w", parent, err)
	}
	defer done()
	if err := r.removeExtensions(ctx, parent, mayGo); err != nil {
		return err
	}
	return leave(ctx)
}

func (r *removal) removeExtensions(
	ctx context.Context,
	parent domain.Namespace,
	mayGo func(ctx context.Context) error,
) error {
	removed := []domain.Namespace{}
	for {
		next, err := r.nextOf(ctx, parent, mayGo, removed)
		if err != nil || next == "" {
			return err
		}
		if err := r.uninstall(ctx, next); err != nil {
			return &RemovalError{extension: next, removed: removed, cause: err}
		}
		removed = append(removed, next)
	}
}

func (r *removal) nextOf(
	ctx context.Context,
	parent domain.Namespace,
	mayGo func(ctx context.Context) error,
	removed []domain.Namespace,
) (domain.Namespace, error) {
	if err := mayGo(ctx); err != nil {
		return "", err
	}
	linked, err := r.graph.ExtensionsOf(ctx, parent)
	if err != nil {
		return "", err
	}
	if err := r.withdraw(ctx, parent); err != nil {
		return "", err
	}
	for _, extension := range linked {
		if err := r.withdraw(ctx, extension); err != nil {
			return "", &RemovalError{extension: extension, removed: removed, cause: err}
		}
	}
	return r.firstInstalled(ctx, linked)
}

func (r *removal) firstInstalled(
	ctx context.Context,
	linked []domain.Namespace,
) (domain.Namespace, error) {
	for _, extension := range linked {
		state, err := r.runtime.GetState(ctx, extension)
		if err != nil {
			return "", fmt.Errorf("get state of %s: %w", extension, err)
		}
		if state.IsInstalled() {
			return extension, nil
		}
	}
	return "", nil
}

func (r *removal) uninstall(
	ctx context.Context,
	extension domain.Namespace,
) error {
	refused := r.runtime.BeginUninstall(ctx, extension, nil)
	if refused != nil && !r.isLeaving(ctx, extension) {
		return refused
	}
	if err := r.runtime.AwaitUninstalled(ctx, extension); err != nil {
		return err
	}
	rt, err := r.runtime.GetRuntime(ctx, extension)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", extension, err)
	}
	if rt == nil || !rt.State.IsInstalled() {
		return nil
	}
	return newStepError(rt.LastReturn)
}

func (r *removal) isLeaving(
	ctx context.Context,
	extension domain.Namespace,
) bool {
	state, err := r.runtime.GetState(ctx, extension)
	return err == nil && (state == domain.ArrowStateUninstalling || !state.IsInstalled())
}
