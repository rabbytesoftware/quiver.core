package advance

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

func (a *advancer) CheckAvailable(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Available, error) {
	exists, err := a.axArrow.Exists(ctx, ns.String())
	if err != nil {
		return nil, fmt.Errorf("check available %s: %w", ns, err)
	}
	if !exists {
		return nil, fmt.Errorf("check available %s: %w", ns, apperrors.ErrNotFound)
	}

	snap, err := a.manifold.FreshSnapshot(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("check available %s: %w", ns, apperrors.FromResolve(err))
	}

	available, _, err := a.RecordAvailable(ctx, ns, func(current domain.Arrow) (*domain.Available, bool, error) {
		target, err := a.aheadOf(ctx, ns, current, snap)
		return target, err == nil, err
	})
	if err != nil {
		return nil, mapSendErr("check available", ns, err)
	}

	a.syncBadge(ctx, ns)
	return available, nil
}

func (a *advancer) aheadOf(
	ctx context.Context,
	ns domain.Namespace,
	current domain.Arrow,
	snap domain.RefSnapshot,
) (*domain.Available, error) {
	target, outdated, err := manifold.Drift(current.SelectorKind, ns.Ref(), current.Resolved, snap)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", apperrors.ErrNotFound, err)
	}
	if !outdated || current.Extends == nil && a.store.KnownAbsent(ctx, ns, target) {
		return nil, nil
	}
	return &target, nil
}

func (a *advancer) TargetUnmoved(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (bool, error) {
	current, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return false, fmt.Errorf("target unmoved %s: %w", ns, apperrors.FromRead(err))
	}
	asking, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()
	snap, err := a.manifold.FreshSnapshot(asking, ns)
	if err != nil {
		return false, fmt.Errorf("target unmoved %s: %w", ns, apperrors.FromResolve(err))
	}
	commit, ok := manifold.RefCommit(current.SelectorKind, ns.Ref(), target.Ref, snap)
	return ok && commit == target.Commit, nil
}

func (a *advancer) RefreshToTarget(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (*domain.Arrow, error) {
	fetched, err := a.FetchTarget(ctx, ns, target, nil)
	if err != nil {
		return nil, fmt.Errorf("refresh to target: %w", err)
	}
	return a.StageTarget(ctx, ns, fetched)
}

func (a *advancer) FetchTarget(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
	known *manifest.Fetched,
) (manifest.Fetched, error) {
	if target.Commit == "" {
		return manifest.Fetched{}, fmt.Errorf("fetch target %s: target has no commit: %w", ns, apperrors.ErrInvalidNamespace)
	}
	exists, err := a.axArrow.Exists(ctx, ns.String())
	if err != nil {
		return manifest.Fetched{}, fmt.Errorf("fetch target %s: %w", ns, err)
	}
	if !exists {
		return manifest.Fetched{}, fmt.Errorf("fetch target %s: %w", ns, apperrors.ErrNotFound)
	}
	fetched, err := a.readTarget(ctx, ns, target, known)
	if err != nil {
		return manifest.Fetched{}, err
	}
	if err := a.RequireAccepted(ctx, ns, fetched.Arrow); err != nil {
		return manifest.Fetched{}, fmt.Errorf("fetch target: %w", err)
	}
	return fetched, nil
}

func (a *advancer) StageTarget(
	ctx context.Context,
	ns domain.Namespace,
	target manifest.Fetched,
) (*domain.Arrow, error) {
	err := a.checkStaged(ctx, ns, target)
	if err != nil {
		return nil, fmt.Errorf("stage target: %w", err)
	}
	m := target.Arrow
	leave, err := a.door.EnterNeeds("update", m)
	if err != nil {
		return nil, fmt.Errorf("stage target %s: %w", ns, err)
	}
	defer leave()
	err = a.replaceCachedManifest(ctx, ns, cacheableAt(m, target.Raw, target.Filename, target.Release))
	if err != nil {
		return nil, fmt.Errorf("stage target %s: %w", ns, err)
	}
	err = a.sendRetryingConflicts(ctx, arrowcmds.RefreshManifest{
		Namespace:  ns,
		ArrowMeta:  m.ArrowMeta,
		Variables:  m.Variables,
		Netbridge:  m.Netbridge,
		Targets:    m.Targets,
		Extends:    m.Extends,
		Extensions: m.Extensions,
		Readme:     m.Readme,
	})
	if err != nil {
		return nil, mapSendErr("stage target", ns, err)
	}
	return m, nil
}
