package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *store) openedFolder(
	ns domain.Namespace,
) (string, error) {
	s.opening.Lock()
	defer s.opening.Unlock()
	rel, err := s.folderOnDisk(ns)
	if err != nil {
		return "", err
	}
	if isPlainPath(rel) {
		return s.underNamespaces(rel)
	}
	return s.renamed(rel, identityDir(ns))
}

func (s *store) folderOnDisk(
	ns domain.Namespace,
) (string, error) {
	current := identityDir(ns)
	path, err := s.underNamespaces(current)
	if err != nil {
		return "", err
	}
	if hasExactEntry(path) {
		return current, nil
	}
	for _, rel := range earlierIdentityDirs(ns) {
		if s.existsExactly(rel) {
			return rel, nil
		}
	}
	if exists(path) {
		return "", ErrWorkDirCollision
	}
	return current, nil
}

func (s *store) renamed(
	rel string,
	current string,
) (string, error) {
	from, err := s.underNamespaces(rel)
	if err != nil {
		return "", err
	}
	to, err := s.underNamespaces(current)
	if err != nil {
		return "", err
	}
	if exists(to) {
		return "", ErrWorkDirCollision
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return "", fmt.Errorf("rename the folder %s: %w", rel, err)
	}
	if err := os.Rename(from, to); err != nil {
		return "", fmt.Errorf("rename the folder %s: %w", rel, err)
	}
	return to, nil
}

func (s *store) underNamespaces(
	rel string,
) (string, error) {
	base := filepath.Clean(s.namespacesPath)
	resolved := filepath.Join(base, filepath.FromSlash(rel))
	if !strings.HasPrefix(resolved, base+string(filepath.Separator)) {
		return "", ErrInvalidNamespace
	}
	return resolved, nil
}

func (s *store) existsExactly(
	rel string,
) bool {
	dir := filepath.Clean(s.namespacesPath)
	for _, name := range strings.Split(rel, domain.NamespaceSeparator) {
		entries, err := os.ReadDir(dir)
		if err != nil || !hasEntry(entries, name) {
			return false
		}
		dir = filepath.Join(dir, name)
	}
	return true
}

func hasExactEntry(
	path string,
) bool {
	entries, err := os.ReadDir(filepath.Dir(path))
	return err == nil && hasEntry(entries, filepath.Base(path))
}

func hasEntry(
	entries []os.DirEntry,
	name string,
) bool {
	for _, e := range entries {
		if e.Name() == name {
			return true
		}
	}
	return false
}

func exists(
	path string,
) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, os.ErrNotExist)
}
