package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

const (
	folderLockPrefix = "folder "
	firstSpare       = 2
)

func (s *store) folderLock(
	ns domain.Namespace,
) *sync.Mutex {
	return s.namespaceLock(folderLockPrefix + ns.String())
}

func (s *store) namespacePath(
	ns domain.Namespace,
) (string, error) {
	found, err := s.find(ns)
	return found.path, err
}

func (s *store) find(
	ns domain.Namespace,
) (place, error) {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	entries, err := s.folders.Read()
	if err != nil {
		return place{}, fmt.Errorf("vault: %w", err)
	}
	return s.placeOf(entries, ns)
}

func (s *store) claimPath(
	ns domain.Namespace,
) (string, error) {
	found, err := s.find(ns)
	if err != nil || (!found.spare && !found.removing) {
		return found.path, err
	}
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err = s.folders.Change(func(entries map[domain.Namespace]folderrecord.Entry) (bool, error) {
		found, err = s.placeOf(entries, ns)
		if err != nil || (!found.spare && !found.removing) {
			return false, err
		}
		entries[ns] = folderrecord.Entry{Folder: found.rel}
		return true, nil
	})
	if err != nil {
		return "", fmt.Errorf("vault: %w", err)
	}
	return found.path, nil
}

func (s *store) markRemoving(
	ns domain.Namespace,
) (found place, err error) {
	found, err = s.find(ns)
	if err != nil || !found.recorded {
		return found, err
	}
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err = s.folders.Change(func(entries map[domain.Namespace]folderrecord.Entry) (bool, error) {
		entries[ns] = folderrecord.Entry{Folder: found.rel, Removing: true}
		return true, nil
	})
	if err != nil {
		return place{}, fmt.Errorf("vault: %w", err)
	}
	return found, nil
}

func (s *store) forgetFolder(
	ns domain.Namespace,
) error {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err := s.folders.Change(func(entries map[domain.Namespace]folderrecord.Entry) (bool, error) {
		delete(entries, ns)
		return true, nil
	})
	if err != nil {
		return fmt.Errorf("vault: %w", err)
	}
	return nil
}

func (s *store) placeOf(
	entries map[domain.Namespace]folderrecord.Entry,
	ns domain.Namespace,
) (place, error) {
	if entry, recorded := entries[ns]; recorded {
		return s.recordedPlace(entry)
	}
	usual, err := s.placeAt(identityDir(ns))
	if err != nil {
		return place{}, err
	}
	claimed, err := s.isClaimed(entries, usual.path)
	if err != nil {
		return place{}, err
	}
	if claimed {
		return s.sparePlace(entries, usual.rel)
	}
	if hasExactEntry(usual.path) {
		return usual, nil
	}
	earlier, found, err := s.earlierPlace(entries, ns)
	if err != nil || found {
		return earlier, err
	}
	if exists(usual.path) {
		return place{}, ErrWorkDirCollision
	}
	return usual, nil
}

func (s *store) recordedPlace(
	entry folderrecord.Entry,
) (place, error) {
	recorded, err := s.placeAt(entry.Folder)
	recorded.recorded = err == nil
	recorded.removing = entry.Removing
	return recorded, err
}

func (s *store) placeAt(
	rel string,
) (place, error) {
	if !folderrecord.IsArrowFolder(rel) {
		return place{}, ErrInvalidNamespace
	}
	path, err := s.underNamespaces(rel)
	if err != nil {
		return place{}, err
	}
	return place{rel: rel, path: path}, nil
}

func (s *store) isClaimed(
	entries map[domain.Namespace]folderrecord.Entry,
	path string,
) (bool, error) {
	for ns, entry := range entries {
		claimed, err := s.placeAt(entry.Folder)
		if err != nil {
			return false, fmt.Errorf("recorded folder of %s: %w", ns, err)
		}
		if samePlace(path, claimed.path) {
			return true, nil
		}
	}
	return false, nil
}

func samePlace(
	path string,
	claimed string,
) bool {
	if path == claimed {
		return true
	}
	pathInfo, pathErr := os.Stat(path)
	claimedInfo, claimedErr := os.Stat(claimed)
	if pathErr == nil && claimedErr == nil {
		return os.SameFile(pathInfo, claimedInfo)
	}
	bothMissing := pathErr != nil && claimedErr != nil
	return bothMissing && strings.EqualFold(path, claimed)
}

func (s *store) earlierPlace(
	entries map[domain.Namespace]folderrecord.Entry,
	ns domain.Namespace,
) (earlier place, found bool, err error) {
	for _, rel := range legacyIdentityDirs(ns) {
		earlier, found, err = s.unclaimedPlace(entries, rel)
		if err != nil || found {
			return earlier, found, err
		}
	}
	return place{}, false, nil
}

func (s *store) unclaimedPlace(
	entries map[domain.Namespace]folderrecord.Entry,
	rel string,
) (earlier place, found bool, err error) {
	earlier, err = s.placeAt(rel)
	if err != nil {
		return place{}, false, err
	}
	if !s.existsExactly(rel) {
		return place{}, false, nil
	}
	claimed, err := s.isClaimed(entries, earlier.path)
	return earlier, !claimed && err == nil, err
}

func (s *store) sparePlace(
	entries map[domain.Namespace]folderrecord.Entry,
	usual string,
) (place, error) {
	for n := firstSpare; ; n++ {
		spare, free, err := s.trySpare(entries, fmt.Sprintf("%s%s%d", usual, hashedMarker, n))
		if err != nil || free {
			return spare, err
		}
	}
}

func (s *store) trySpare(
	entries map[domain.Namespace]folderrecord.Entry,
	rel string,
) (spare place, free bool, err error) {
	spare, err = s.placeAt(rel)
	if err != nil {
		return place{}, false, err
	}
	spare.spare = true
	claimed, err := s.isClaimed(entries, spare.path)
	if err != nil || claimed {
		return place{}, false, err
	}
	_, err = os.Lstat(filepath.Clean(spare.path))
	if errors.Is(err, os.ErrNotExist) {
		return spare, true, nil
	}
	if err != nil {
		return place{}, false, fmt.Errorf("look for a free folder name: %w", err)
	}
	return place{}, false, nil
}
