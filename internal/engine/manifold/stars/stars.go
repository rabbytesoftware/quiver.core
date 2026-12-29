package stars

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
)

const defaultStarTTL = 24 * time.Hour

func Of(
	ctx context.Context,
	lookup hosts.Lookup,
	clock func() time.Time,
	ns domain.Namespace,
	known *int,
	checkedAt time.Time,
) (stars *int, askedAt time.Time, err error) {
	if clock().Sub(checkedAt) < starTTL() {
		return known, checkedAt, nil
	}
	host, ok := lookup(ns)
	if !ok {
		return known, clock(), nil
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
		return known, clock(), nil
	}
	return metadata.Stars, clock(), nil
}

func starTTL() time.Duration {
	ttl, err := time.ParseDuration(config.GetArrows().StarTTL)
	if err != nil || ttl <= 0 {
		return defaultStarTTL
	}
	return ttl
}
