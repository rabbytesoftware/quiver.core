package vault

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/index"
)

func (s *store) sweep() {
	s.sweepArrows()
	s.sweepCollections()

	err := s.withIndex(func(i *index.Index) error { return i.EvictExpired(s.clock()) })
	if err != nil && !errors.Is(err, ErrClosed) {
		slog.WarnContext(context.Background(), "vault sweep: evict index rows", "err", err)
	}
}

func (s *store) sweepArrows() {
	entries, err := os.ReadDir(s.vaultPath)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), metaSuffix) {
			continue
		}
		meta, err := readMeta(filepath.Join(s.vaultPath, e.Name()))
		if err != nil || s.clock().Sub(meta.CachedAt) <= s.ttl {
			continue
		}
		s.sweepCacheEntry(strings.TrimSuffix(e.Name(), metaSuffix))
	}
}

// sweepCacheEntry removes one expired cache entry under its namespace's
// lock; an entry whose namespace cannot be read is left alone.
func (s *store) sweepCacheEntry(name string) {
	ns, ok := s.cachedNamespace(name + metaSuffix)
	if !ok {
		return
	}
	mu := s.namespaceLock(string(ns))
	mu.Lock()
	defer mu.Unlock()
	_ = deleteCacheEntry(s, name)
}

func (s *store) sweepCollections() {
	cached, err := s.cachedCollections(isRowFolder)
	if err != nil {
		slog.WarnContext(context.Background(), "vault sweep: look for collections", "err", err)
	}
	for _, collection := range cached {
		if s.clock().Sub(collection.cachedAt) <= s.ttl {
			continue
		}
		_ = deleteCollection(s, collection.ns)
	}
}
