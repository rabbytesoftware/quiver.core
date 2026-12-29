package advance

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

// CheckAvailable re-resolves ns against a live snapshot, records the answer
// as the row's Available and syncs the runtime badge to it. Unlike the
// passive check it reports failures, and records nothing when it fails.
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
		target, outdated, err := manifold.Drift(current.SelectorKind, ns.Ref(), current.Resolved, snap)
		if err != nil {
			return nil, false, fmt.Errorf("%w: %w", apperrors.ErrNotFound, err)
		}
		if !outdated || a.store.KnownAbsent(ctx, ns, target) {
			return nil, true, nil
		}
		return &target, true, nil
	})
	if err != nil {
		return nil, mapSendErr("check available", ns, err)
	}

	a.syncBadge(ctx, ns)
	return available, nil
}

// TargetUnmoved reports whether target's ref still stands at target's commit
// on the remote right now, reading the ref where the row's kind says it
// lives: an escaped branch pin reads its branch even when a same-name tag
// exists.
func (a *advancer) TargetUnmoved(
	ctx context.Context,
	ns domain.Namespace,
	target domain.Available,
) (bool, error) {
	current, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return false, fmt.Errorf("target unmoved %s: %w", ns, apperrors.FromRead(err))
	}
	snap, err := a.manifold.FreshSnapshot(ctx, ns)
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
	if target.Commit == "" {
		return nil, fmt.Errorf("refresh to target %s: target has no commit: %w", ns, apperrors.ErrInvalidNamespace)
	}

	current, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return nil, fmt.Errorf("refresh to target %s: %w", ns, apperrors.FromRead(err))
	}

	return a.stage(ctx, current, target, arrowcmds.RefreshManifest{Namespace: ns})
}

func (a *advancer) RenewDraft(
	ctx context.Context,
	ns domain.Namespace,
) error {
	row, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("renew draft %s: %w", ns, apperrors.FromRead(err))
	}
	if !manifold.IsEarlierDraft(row) || row.Available != nil || row.Resolved.Commit == "" {
		return nil
	}
	installed := domain.Available{Ref: row.Resolved.Ref, Commit: row.Resolved.Commit}
	_, err = a.stage(ctx, row, installed, arrowcmds.RefreshManifest{Namespace: ns, Installed: &row.Resolved})
	return err
}

func (a *advancer) stage(
	ctx context.Context,
	current domain.Arrow,
	target domain.Available,
	command arrowcmds.RefreshManifest,
) (*domain.Arrow, error) {
	ns := command.Namespace
	m, raw, filename, err := a.manifestAt(ctx, ns, target, false)
	if err != nil {
		return nil, fmt.Errorf("refresh to target %s: %w", ns, apperrors.FromResolve(err))
	}
	isInstalled := target == domain.Available{Ref: current.Resolved.Ref, Commit: current.Resolved.Commit}
	if !isInstalled {
		err = a.requireAccepted(ctx, ns, &current, m, target.Ref)
	}
	if err != nil {
		return nil, fmt.Errorf("refresh to target %s: %w", ns, err)
	}
	if err := a.replaceCachedManifest(ctx, ns, cacheableAt(m, raw, filename, target)); err != nil {
		return nil, fmt.Errorf("refresh to target %s: %w", ns, err)
	}

	command.ArrowMeta = m.ArrowMeta
	command.Variables = m.Variables
	command.Netbridge = m.Netbridge
	command.Targets = m.Targets
	command.Extending = m.Extending
	command.Readme = m.Readme
	if err := a.sendRetryingConflicts(ctx, command); err != nil {
		return nil, mapSendErr("refresh to target", ns, err)
	}

	m.Namespace = ns
	return m, nil
}
