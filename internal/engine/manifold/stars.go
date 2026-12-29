package manifold

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const defaultStarTTL = 24 * time.Hour

func (m *manifold) Stars(
	ctx context.Context,
	ns domain.Namespace,
	known *int,
	checkedAt time.Time,
) (stars *int, askedAt time.Time, err error) {
	if m.clock().Sub(checkedAt) < starTTL() {
		return known, checkedAt, nil
	}
	host, ok := m.hosts(ns)
	if !ok {
		return known, m.clock(), nil
	}
	metadata, err := host.RepoMetadata(ctx, domain.Namespace(ns.GetQUID()))
	wait, _ := throttle.AskedIn(err)
	if wait > 0 || (err != nil && errors.Is(ctx.Err(), context.Canceled)) {
		return known, checkedAt, fmt.Errorf("manifold: stars %s: %w", ns, err)
	}
	if err != nil {
		slog.DebugContext(ctx, "manifold: stars: no answer", "ns", ns, "err", err)
	}
	if metadata.Stars == nil {
		return known, m.clock(), nil
	}
	return metadata.Stars, m.clock(), nil
}

func starTTL() time.Duration {
	ttl, err := time.ParseDuration(config.GetArrows().StarTTL)
	if err != nil || ttl <= 0 {
		return defaultStarTTL
	}
	return ttl
}
