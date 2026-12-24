package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
)

const (
	folderLockPrefix = "folder "
	firstSpare       = 2
)

func (s *store) holdFolders(
	rows ...domain.Namespace,
) (release func(), err error) {
	rows = slices.Sorted(slices.Values(rows))
	for _, ns := range rows {
		s.folderLock(ns).Lock()
	}
	releaseRecord, err := s.folders.Hold(rows...)
	if err != nil {
		s.unlockFolders(rows)
		return nil, fmt.Errorf("vault: %w", err)
	}
	return func() {
		releaseRecord()
		s.unlockFolders(rows)
	}, nil
}

func (s *store) unlockFolders(
	rows []domain.Namespace,
) {
	for _, ns := range rows {
		s.folderLock(ns).Unlock()
	}
}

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
	folders, err := s.folders.Read()
	if err != nil {
		return place{}, fmt.Errorf("vault: %w", err)
	}
	return s.placeOf(folders, ns)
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
	err = s.folders.Change(func(folders *folderrecord.Folders) (bool, error) {
		found, err = s.placeOf(*folders, ns)
		if err != nil || (!found.spare && !found.removing) {
			return false, err
		}
		folders.Rows[ns] = folderrecord.Entry{Folder: found.rel}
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
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err = s.folders.Change(func(folders *folderrecord.Folders) (bool, error) {
		found, err = s.placeOf(*folders, ns)
		if err != nil {
			return false, err
		}
		if !folders.NestedKept {
			return false, ErrFoldersNotKept
		}
		if !found.recorded {
			return false, nil
		}
		folders.Rows[ns] = folderrecord.Entry{Folder: found.rel, Removing: true}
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
	err := s.folders.Change(func(folders *folderrecord.Folders) (bool, error) {
		delete(folders.Rows, ns)
		return true, nil
	})
	if err != nil {
		return fmt.Errorf("vault: %w", err)
	}
	return nil
}

func (s *store) placeOf(
	folders folderrecord.Folders,
	ns domain.Namespace,
) (place, error) {
	found, err := s.lookUp(folders, ns)
	if err == nil && found.nested && !found.recorded {
		return place{}, ErrFoldersNotKept
	}
	return found, err
}

func (s *store) lookUp(
	folders folderrecord.Folders,
	ns domain.Namespace,
) (place, error) {
	if entry, recorded := folders.Rows[ns]; recorded {
		return s.recordedPlace(folders, entry)
	}
	usual, err := s.placeAt(identityDir(ns))
	if err != nil {
		return place{}, err
	}
	claimed, err := s.isClaimed(folders, usual.path)
	if err != nil {
		return place{}, err
	}
	if claimed {
		return s.sparePlace(folders, usual.rel)
	}
	if hasExactEntry(usual.path) {
		return usual, nil
	}
	earlier, found, err := s.earlierPlace(folders, ns)
	if err != nil || found {
		return earlier, err
	}
	if exists(usual.path) {
		return place{}, ErrWorkDirCollision
	}
	return usual, nil
}

func (s *store) recordedPlace(
	folders folderrecord.Folders,
	entry folderrecord.Entry,
) (place, error) {
	recorded, err := s.placeAt(entry.Folder)
	if err != nil {
		return place{}, err
	}
	recorded.recorded = true
	recorded.removing = entry.Removing
	recorded.inside = nested.In(entry.Folder, recordedFolders(folders))
	return recorded, nil
}

func recordedFolders(
	folders folderrecord.Folders,
) []string {
	recorded := make([]string, 0, len(folders.Rows))
	for _, entry := range folders.Rows {
		recorded = append(recorded, entry.Folder)
	}
	return recorded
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
	return place{rel: rel, path: path, nested: len(nested.Holders(rel)) > 0}, nil
}

func (s *store) isClaimed(
	folders folderrecord.Folders,
	path string,
) (bool, error) {
	for ns, entry := range folders.Rows {
		claimed, err := s.claimedBy(folders, entry)
		if err != nil {
			return false, fmt.Errorf("recorded folder of %s: %w", ns, err)
		}
		if slices.ContainsFunc(claimed, func(claim string) bool { return samePlace(path, claim) }) {
			return true, nil
		}
	}
	return false, nil
}

func (s *store) claimedBy(
	folders folderrecord.Folders,
	entry folderrecord.Entry,
) ([]string, error) {
	recorded, err := s.placeAt(entry.Folder)
	if err != nil {
		return nil, err
	}
	claimed := []string{recorded.path}
	if !folders.NestedKept {
		return claimed, nil
	}
	for range nested.Holders(entry.Folder) {
		claimed = append(claimed, filepath.Dir(claimed[len(claimed)-1]))
	}
	return claimed, nil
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
	folders folderrecord.Folders,
	ns domain.Namespace,
) (earlier place, found bool, err error) {
	for _, rel := range legacyIdentityDirs(ns) {
		earlier, found, err = s.unclaimedPlace(folders, rel)
		if err != nil || found {
			return earlier, found, err
		}
	}
	return place{}, false, nil
}

func (s *store) unclaimedPlace(
	folders folderrecord.Folders,
	rel string,
) (earlier place, found bool, err error) {
	earlier, err = s.placeAt(rel)
	if err != nil {
		return place{}, false, err
	}
	isLeftBehind := earlier.nested && folders.NestedKept
	if isLeftBehind {
		return place{}, false, nil
	}
	isThere, err := s.existsExactly(rel)
	if err != nil || !isThere {
		return place{}, false, err
	}
	claimed, err := s.isClaimed(folders, earlier.path)
	return earlier, !claimed && err == nil, err
}

func (s *store) sparePlace(
	folders folderrecord.Folders,
	usual string,
) (place, error) {
	for n := firstSpare; ; n++ {
		spare, free, err := s.trySpare(folders, fmt.Sprintf("%s%s%d", usual, hashedMarker, n))
		if err != nil || free {
			return spare, err
		}
	}
}

func (s *store) trySpare(
	folders folderrecord.Folders,
	rel string,
) (spare place, free bool, err error) {
	spare, err = s.placeAt(rel)
	if err != nil {
		return place{}, false, err
	}
	spare.spare = true
	claimed, err := s.isClaimed(folders, spare.path)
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
