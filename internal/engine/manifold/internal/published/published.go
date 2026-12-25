package published

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/versioning"
)

type Published interface {
	LatestStable(
		ctx context.Context,
		ns domain.Namespace,
	) (string, error)
	DefaultBranch(
		ctx context.Context,
		ns domain.Namespace,
	) (branch, hash string, err error)
}

type published struct {
	snapshots versioning.Snapshots
}

func New(
	snapshots versioning.Snapshots,
) Published {
	return &published{snapshots: snapshots}
}

func (p *published) LatestStable(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	snap, err := p.snapshots.Snapshot(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("manifold: latest stable: %w", err)
	}
	latest, ok := versioning.LatestStable(snap)
	if !ok {
		return "", fmt.Errorf("manifold: latest stable %s: %w", ns, models.ErrNoLatestStable)
	}
	return latest, nil
}

func (p *published) DefaultBranch(
	ctx context.Context,
	ns domain.Namespace,
) (branch, hash string, err error) {
	snap, err := p.snapshots.Snapshot(ctx, ns)
	if err != nil {
		return "", "", fmt.Errorf("manifold: default branch: %w", err)
	}
	branch, hash, ok := versioning.DefaultBranch(snap)
	if !ok {
		return "", "", fmt.Errorf("manifold: default branch %s: %w", ns, versioning.ErrUnknownSelector)
	}
	return branch, hash, nil
}
