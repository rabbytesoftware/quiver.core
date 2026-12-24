package versionclaim

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const defaultTTL = time.Hour

type VersionClaim interface {
	Claim(
		ctx context.Context,
		ns domain.Namespace,
		lastCheckedAt time.Time,
	) (bool, error)
}

type versionClaim struct {
	db    storage.Store
	clock func() time.Time
	ttl   time.Duration
}

func New(
	db storage.Store,
	clock func() time.Time,
) VersionClaim {
	return &versionClaim{db: db, clock: clock, ttl: configuredTTL()}
}

func configuredTTL() time.Duration {
	ttl, err := time.ParseDuration(config.GetArrows().VersionCheckTTL)
	if err != nil || ttl <= 0 {
		return defaultTTL
	}
	return ttl
}

func (c *versionClaim) Claim(
	ctx context.Context,
	ns domain.Namespace,
	lastCheckedAt time.Time,
) (bool, error) {
	now := c.clock()
	if now.Sub(lastCheckedAt) < c.ttl {
		return false, nil
	}
	return c.db.ClaimVersionCheck(ctx, ns, now, c.ttl)
}
