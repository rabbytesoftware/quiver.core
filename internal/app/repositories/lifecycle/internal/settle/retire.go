package settle

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (s *settler) retireAfterCommit(
	ctx context.Context,
	ns domain.Namespace,
) {
	pending := s.pendingOf(ctx, ns)
	s.retire(ctx, ns, pending.All(), domainRuntime.DepSyncInfo{})
}

func (s *settler) retireAfterRestore(
	ctx context.Context,
	ns domain.Namespace,
) {
	pending := s.pendingOf(ctx, ns)
	s.retire(ctx, ns, pending.Unkept(), domainRuntime.DepSyncInfo{KeptDeps: pending.KeptDeps})
}

func (s *settler) pendingOf(
	ctx context.Context,
	ns domain.Namespace,
) domainRuntime.DepSyncInfo {
	rt, err := s.runtime.GetRuntime(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "update: read the dependencies it touched", "ns", ns, "err", err)
	}
	if err != nil || rt == nil || rt.PendingDepSync == nil {
		return domainRuntime.DepSyncInfo{}
	}
	return *rt.PendingDepSync
}

func (s *settler) retire(
	ctx context.Context,
	ns domain.Namespace,
	names []domain.Namespace,
	pending domainRuntime.DepSyncInfo,
) {
	if len(names) == 0 {
		return
	}
	left, err := s.deps.Retire(ctx, ns, names)
	if err != nil {
		slog.WarnContext(ctx, "update: dependencies stay until the next start or update", "ns", ns, "left", left, "err", err)
	}
	pending.LeftDeps = left
	if err := s.runtime.SettleDepSync(ctx, ns, pending); err != nil {
		slog.WarnContext(ctx, "update: settle the dependencies it touched", "ns", ns, "err", err)
	}
}
