package settle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (s *settler) restoreInstalled(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := s.stageInstalled(ctx, ns); err != nil {
		slog.WarnContext(ctx, "update: restore the installed manifest", "ns", ns, "err", err)
	}
}

func (s *settler) stageInstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	row, err := s.arrow.Get(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) {
		s.forgetInstalled(ctx, ns)
	}
	if err != nil {
		return fmt.Errorf("read %s to restore its installed manifest: %w", ns, err)
	}
	installed := s.manifests.Installed(ns, domain.Available{Ref: row.Resolved.Ref, Commit: row.Resolved.Commit})
	if installed == nil {
		return nil
	}
	if err := s.drops.Restore(ctx, *row, *installed); err != nil {
		slog.WarnContext(ctx, "update: give back what a dependency exposed", "ns", ns, "err", err)
	}
	if _, err := s.arrow.StageTarget(ctx, ns, *installed); err != nil {
		return fmt.Errorf("restore the installed manifest of %s: %w", ns, err)
	}
	s.settleKept(ctx, ns)
	s.forgetInstalled(ctx, ns)
	s.drops.Arm()
	return nil
}

func (s *settler) settleKept(
	ctx context.Context,
	ns domain.Namespace,
) {
	rt, err := s.runtime.GetRuntime(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "update: read the dependencies it touched", "ns", ns, "err", err)
		return
	}
	pending := rt.PendingDeps()
	if len(pending.Unkept()) == 0 {
		return
	}
	s.settleDeps(ctx, ns, domainRuntime.DepSyncInfo{KeptDeps: pending.KeptDeps})
}

func (s *settler) settleDeps(
	ctx context.Context,
	ns domain.Namespace,
	pending domainRuntime.DepSyncInfo,
) {
	if err := s.runtime.SettleDepSync(ctx, ns, pending); err != nil {
		slog.WarnContext(ctx, "update: settle the dependencies it touched", "ns", ns, "err", err)
	}
}

func (s *settler) forgetInstalled(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := s.manifests.ForgetInstalled(ns); err != nil {
		slog.WarnContext(ctx, "update: delete the manifest kept for a restore", "ns", ns, "err", err)
	}
}
