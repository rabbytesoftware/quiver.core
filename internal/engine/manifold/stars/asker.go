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

type asker struct {
	hosts hosts.Lookup
	clock func() time.Time
}

func New(
	lookup hosts.Lookup,
	clock func() time.Time,
) Stars {
	return &asker{hosts: hosts.Or(lookup), clock: clock}
}

func (a *asker) Stars(
	ctx context.Context,
	ns domain.Namespace,
	known *int,
	checkedAt time.Time,
) (stars *int, askedAt time.Time, err error) {
	if a.clock().Sub(checkedAt) < starTTL() {
		return known, checkedAt, nil
	}
	host, ok := a.hosts(ns)
	if !ok {
		return known, a.clock(), nil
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
		return known, a.clock(), nil
	}
	return metadata.Stars, a.clock(), nil
}

func starTTL() time.Duration {
	ttl, err := time.ParseDuration(config.GetArrows().StarTTL)
	if err != nil || ttl <= 0 {
		return defaultStarTTL
	}
	return ttl
}
