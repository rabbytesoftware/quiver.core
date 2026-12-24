package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	shallowestCollection = 3
	deepestCollection    = 4
)

type cachedCollection struct {
	ns       domain.Namespace
	cachedAt time.Time
}

func (s *store) cachedCollections() ([]cachedCollection, error) {
	info, err := os.Stat(s.namespacesPath)
	if errors.Is(err, os.ErrNotExist) {
		return []cachedCollection{}, nil
	}
	if err != nil {
		return []cachedCollection{}, fmt.Errorf("vault collections: %w", err)
	}
	if !info.IsDir() {
		return []cachedCollection{}, fmt.Errorf("vault collections: %s is not a directory", s.namespacesPath)
	}
	return s.collectionsUnder("", 0)
}

func (s *store) collectionsUnder(
	rel string,
	depth int,
) ([]cachedCollection, error) {
	dir := filepath.Join(s.namespacesPath, filepath.FromSlash(rel))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []cachedCollection{}, fmt.Errorf("vault collections: %w", err)
	}
	found := []cachedCollection{}
	failures := []error{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		below, err := s.collectionsAt(strings.TrimPrefix(rel+"/"+entry.Name(), "/"), depth+1)
		found = append(found, below...)
		failures = append(failures, err)
	}
	return found, errors.Join(failures...)
}

func (s *store) collectionsAt(
	rel string,
	depth int,
) ([]cachedCollection, error) {
	if depth < shallowestCollection {
		return s.collectionsUnder(rel, depth)
	}
	if own, isCollection := s.collectionIn(rel); isCollection {
		return []cachedCollection{own}, nil
	}
	if depth == deepestCollection || strings.Contains(rel, "@") {
		return []cachedCollection{}, nil
	}
	return s.collectionsUnder(rel, depth)
}

func (s *store) collectionIn(
	rel string,
) (found cachedCollection, isCollection bool) {
	path := filepath.Join(s.namespacesPath, filepath.FromSlash(rel), quiverFilename)
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return cachedCollection{}, false
	}
	onDisk := quiverOnDisk{}
	if json.Unmarshal(data, &onDisk) != nil || onDisk.Collection == nil || onDisk.CachedAt.IsZero() {
		return cachedCollection{}, false
	}
	ns := decodeNSDir(rel)
	if isHashed(rel) {
		ns = onDisk.Collection.Namespace
	}
	return cachedCollection{ns: ns, cachedAt: onDisk.CachedAt}, ns != "" && s.isFolderOf(ns, rel)
}

func (s *store) isFolderOf(
	ns domain.Namespace,
	rel string,
) bool {
	found, err := s.find(ns)
	return err == nil && found.rel == rel
}
