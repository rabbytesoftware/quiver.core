package providers

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	repoMetadataTTL        = time.Hour
	repoMetadataFailureTTL = 10 * time.Minute
	repoMetadataMaxEntries = 4096
)

type repoMetadataEntry struct {
	ready      chan struct{}
	meta       domain.RepoMetadata
	err        error
	answeredAt time.Time
}

type repoMetadataCache struct {
	mu      sync.Mutex
	entries map[string]*repoMetadataEntry
	limit   *RateLimitedError
	limited time.Time
	now     func() time.Time
}

type repoMetadataLoad func(
	ctx context.Context,
) (domain.RepoMetadata, error)

func newRepoMetadataCache(
	now func() time.Time,
) *repoMetadataCache {
	return &repoMetadataCache{
		entries: make(map[string]*repoMetadataEntry),
		now:     now,
	}
}

func (c *repoMetadataCache) get(
	ctx context.Context,
	key string,
	load repoMetadataLoad,
) (domain.RepoMetadata, error) {
	if limit := c.stillLimited(); limit != nil {
		return domain.RepoMetadata{}, limit
	}
	entry, owner := c.claim(key)
	if owner {
		go c.fill(context.WithoutCancel(ctx), entry, load)
	}

	select {
	case <-entry.ready:
		return entry.meta, entry.err
	case <-ctx.Done():
		return domain.RepoMetadata{}, ctx.Err()
	}
}

func (c *repoMetadataCache) fill(
	ctx context.Context,
	entry *repoMetadataEntry,
	load repoMetadataLoad,
) {
	defer close(entry.ready)

	entry.meta, entry.err = load(ctx)
	entry.answeredAt = c.now()
	c.noteLimit(entry.err)
}

func (c *repoMetadataCache) noteLimit(
	answer error,
) {
	var limit *RateLimitedError
	if !errors.As(answer, &limit) || limit.RetryAfter <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limit, c.limited = limit, c.now().Add(limit.RetryAfter)
}

func (c *repoMetadataCache) stillLimited() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	left := c.limited.Sub(c.now())
	if left <= 0 {
		return nil
	}
	return &RateLimitedError{Host: c.limit.Host, RetryAfter: left}
}

func (c *repoMetadataCache) claim(
	key string,
) (*repoMetadataEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if entry, ok := c.entries[key]; ok && !c.expired(entry) {
		return entry, false
	}
	if len(c.entries) >= repoMetadataMaxEntries {
		clear(c.entries)
	}
	entry := &repoMetadataEntry{ready: make(chan struct{})}
	c.entries[key] = entry
	return entry, true
}

func (c *repoMetadataCache) expired(
	entry *repoMetadataEntry,
) bool {
	select {
	case <-entry.ready:
	default:
		return false
	}
	return c.now().Sub(entry.answeredAt) >= entry.ttl()
}

func (e *repoMetadataEntry) ttl() time.Duration {
	var limit *RateLimitedError
	if errors.As(e.err, &limit) && limit.RetryAfter > 0 {
		return limit.RetryAfter
	}
	if e.err != nil {
		return repoMetadataFailureTTL
	}
	return repoMetadataTTL
}
