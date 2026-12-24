package providers

import (
	"context"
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
	entry, owner := c.claim(key)
	if owner {
		entry.meta, entry.err = load(context.WithoutCancel(ctx))
		entry.answeredAt = c.now()
		close(entry.ready)
	}

	select {
	case <-entry.ready:
		return entry.meta, entry.err
	case <-ctx.Done():
		return domain.RepoMetadata{}, ctx.Err()
	}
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
	if e.err != nil {
		return repoMetadataFailureTTL
	}
	return repoMetadataTTL
}
