package settle

import (
	"context"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *settler) retireDropped(
	ctx context.Context,
	ns domain.Namespace,
) {
	rt, err := s.runtime.GetRuntime(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "update: read the dependencies it touched", "ns", ns, "err", err)
		return
	}
	if rt == nil || rt.PendingDepSync == nil {
		return
	}
	touched := slices.Concat(rt.PendingDepSync.AddedDeps, rt.PendingDepSync.RemovedDeps)
	left, err := s.deps.Retire(ctx, touched)
	if err != nil {
		slog.WarnContext(ctx, "update: dependencies stay until its next update", "ns", ns, "left", left, "err", err)
	}
	if err := s.runtime.SettleDepSync(ctx, ns, left); err != nil {
		slog.WarnContext(ctx, "update: settle the dependencies it touched", "ns", ns, "err", err)
	}
}
