package refresh

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func ManifestRefresh(
	cat ManifestCatalog,
	updateTarget func(
		ns domain.Namespace,
	) (domain.Available, bool),
	switches Switches,
) runtime.RefreshManifestFn {
	return func(
		ctx context.Context,
		ns domain.Namespace,
		method string,
	) (*domain.Arrow, error) {
		version, isSwitching, err := switches.Refresh(ctx, ns)
		if err != nil {
			return nil, fmt.Errorf("refresh manifest %s: %w", ns, err)
		}
		if isSwitching {
			return version, nil
		}
		return nil, refreshManifest(ctx, cat, updateTarget, ns, method)
	}
}

func refreshManifest(
	ctx context.Context,
	cat ManifestCatalog,
	updateTarget func(
		ns domain.Namespace,
	) (domain.Available, bool),
	ns domain.Namespace,
	method string,
) error {
	row, err := cat.Get(ctx, ns)
	if err != nil {
		return fmt.Errorf("refresh manifest %s: %w", ns, err)
	}
	release, err := builtRelease(ns, row, method, updateTarget)
	if err != nil {
		return fmt.Errorf("refresh manifest %s: %w", ns, err)
	}
	if _, err := cat.RefreshToTarget(ctx, ns, release); err != nil {
		return fmt.Errorf("refresh manifest %s: %w", ns, err)
	}
	return nil
}

func builtRelease(
	ns domain.Namespace,
	row *domain.Arrow,
	method string,
	updateTarget func(domain.Namespace) (domain.Available, bool),
) (domain.Available, error) {
	if method != domain.MethodUpdate {
		return domain.Available{Ref: row.Resolved.Ref, Commit: row.Resolved.Commit}, nil
	}
	target, ok := updateTarget(ns)
	if !ok {
		return domain.Available{}, fmt.Errorf("no update in flight: %w", apperrors.ErrStateViolation)
	}
	return target, nil
}
