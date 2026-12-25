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
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

const (
	shallowestCollection = 3
	deepestCollection    = 4
)

type cachedCollection struct {
	ns       domain.Namespace
	cachedAt time.Time
}

func (s *store) cachedCollections(
	isSkipped func(folder string) bool,
) ([]cachedCollection, error) {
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
	return s.collectionsUnder("", 0, isSkipped)
}

func (s *store) collectionsUnder(
	rel string,
	depth int,
	isSkipped func(folder string) bool,
) ([]cachedCollection, error) {
	dir := filepath.Join(s.namespacesPath, filepath.FromSlash(rel))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []cachedCollection{}, fmt.Errorf("vault collections: %w", err)
	}
	found := []cachedCollection{}
	failures := []error{}
	for _, entry := range entries {
		if !entry.IsDir() || isSkipped(entry.Name()) {
			continue
		}
		below, err := s.collectionsAt(strings.TrimPrefix(rel+"/"+entry.Name(), "/"), depth+1, isSkipped)
		found = append(found, below...)
		failures = append(failures, err)
	}
	return found, errors.Join(failures...)
}

func (s *store) collectionsAt(
	rel string,
	depth int,
	isSkipped func(folder string) bool,
) ([]cachedCollection, error) {
	if depth < shallowestCollection {
		return s.collectionsUnder(rel, depth, isSkipped)
	}
	own, isCollection, err := s.collectionIn(rel)
	if err != nil {
		return []cachedCollection{}, fmt.Errorf("vault collections: %s: %w", rel, err)
	}
	if isCollection {
		return []cachedCollection{own}, nil
	}
	if depth == deepestCollection || isRowFolder(rel) {
		return []cachedCollection{}, nil
	}
	return s.collectionsUnder(rel, depth, isSkipped)
}

func (s *store) collectionIn(
	rel string,
) (found cachedCollection, isCollection bool, err error) {
	path := filepath.Join(s.namespacesPath, filepath.FromSlash(rel), quiverFilename)
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return cachedCollection{}, false, nil
	}
	onDisk := quiverOnDisk{}
	if json.Unmarshal(data, &onDisk) != nil || onDisk.Collection == nil || onDisk.CachedAt.IsZero() {
		return cachedCollection{}, false, nil
	}
	ns := pathsafe.NamespaceOf(rel)
	if pathsafe.IsCut(rel) {
		ns = onDisk.Collection.Namespace
	}
	if ns == "" {
		return cachedCollection{}, false, nil
	}
	isCollection, err = s.isFolderOf(ns, rel)
	return cachedCollection{ns: ns, cachedAt: onDisk.CachedAt}, isCollection, err
}

func (s *store) isFolderOf(
	ns domain.Namespace,
	rel string,
) (bool, error) {
	found, err := s.find(ns)
	isOfNobody := errors.Is(err, ErrWorkDirCollision) || errors.Is(err, ErrInvalidNamespace) || errors.Is(err, ErrFoldersNotKept)
	if isOfNobody {
		return false, nil
	}
	return err == nil && found.rel == rel, err
}

func isRowFolder(
	folder string,
) bool {
	return strings.Contains(folder, "@")
}

func isNoFolder(
	_ string,
) bool {
	return false
}
