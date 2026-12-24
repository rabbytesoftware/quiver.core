package settle

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *settler) RetireLeft(
	ctx context.Context,
) {
	arrows, err := s.arrow.List(ctx, nil)
	if err != nil {
		slog.WarnContext(ctx, "update: look for dependencies that are left", "err", err)
		return
	}
	for _, arrow := range arrows {
		s.retireLeftOfAll(ctx, arrow.Versions)
	}
}

func (s *settler) retireLeftOfAll(
	ctx context.Context,
	versions []models.VersionView,
) {
	for _, version := range versions {
		s.retireLeftOf(ctx, version.Namespace)
	}
}

func (s *settler) retireLeftOf(
	ctx context.Context,
	ns domain.Namespace,
) {
	pending := s.pendingOf(ctx, ns)
	if len(pending.LeftDeps) == 0 || !s.commits.Begin(ns) {
		return
	}
	boundCtx, cancel := s.commits.Bound(ctx, restoreTimeout)
	defer cancel()
	defer s.releaseSettled(boundCtx, ns)
	s.retire(boundCtx, ns, pending.LeftDeps, pending)
}
