package vault

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/claim"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

const (
	folderLockPrefix = "folder "
	firstSpare       = 2
)

func (s *store) claimFolder(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	isMade := func(found place) bool { return exists(found.path) }
	return s.claimUnless(ctx, ns, isMade, s.makeFolder)
}

func (s *store) claimName(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	isNamed := func(place) bool { return true }
	return s.claimUnless(ctx, ns, isNamed, s.claimPath)
}

func (s *store) claimUnless(
	ctx context.Context,
	ns domain.Namespace,
	isEnough func(
		found place,
	) bool,
	claim func(
		ctx context.Context,
		ns domain.Namespace,
	) (string, error),
) (string, error) {
	lock := s.folderLock(ns)
	lock.Lock()
	defer lock.Unlock()
	found, err := s.find(ns)
	isClaimed := err == nil && !mustRecord(ns, found) && isEnough(found)
	if err != nil || isClaimed {
		return found.path, err
	}
	release, err := s.folders.Hold(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("vault: %w", err)
	}
	defer release()
	return claim(ctx, ns)
}

func (s *store) makeFolder(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	dir, err := s.claimPath(ctx, ns)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("workdir %s: %w", ns, err)
	}
	return dir, nil
}

func mustRecord(
	ns domain.Namespace,
	found place,
) bool {
	couldBeNested := !found.recorded && strings.Contains(ns.Ref(), "/")
	return found.spare || found.removing || couldBeNested
}

func (s *store) holdFolders(
	ctx context.Context,
	rows ...domain.Namespace,
) (release func(), err error) {
	rows = slices.Sorted(slices.Values(rows))
	for _, ns := range rows {
		s.folderLock(ns).Lock()
	}
	releaseRecord, err := s.folders.Hold(ctx, rows...)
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
	return s.lookUp(folders, ns)
}

func (s *store) claimPath(
	ctx context.Context,
	ns domain.Namespace,
) (string, error) {
	found, err := s.find(ns)
	if err != nil || !mustRecord(ns, found) {
		return found.path, err
	}
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err = s.folders.Change(ctx, func(folders *folderrecord.Folders) (bool, error) {
		found, err = s.lookUp(*folders, ns)
		if err != nil || !mustRecord(ns, found) {
			return false, err
		}
		folders.Give(ns, folderrecord.Entry{Folder: found.rel})
		return true, nil
	})
	if err != nil {
		return "", fmt.Errorf("vault: %w", err)
	}
	return found.path, nil
}

func (s *store) lookUp(
	folders folderrecord.Folders,
	ns domain.Namespace,
) (place, error) {
	if entry, isRecorded := folders.Rows[ns]; isRecorded {
		return s.recordedPlace(folders, entry.Folder)
	}
	if removal, isOrdered := folders.OrderedFor(ns); isOrdered {
		found, err := s.recordedPlace(folders, removal.Folder)
		found.removing = true
		return found, err
	}
	if s.unsure[ns] {
		return place{}, ErrFoldersNotKept
	}
	usual, err := s.placeAt(pathsafe.Folder(ns))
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
	folder string,
) (place, error) {
	recorded, err := s.placeAt(folder)
	if err != nil {
		return place{}, err
	}
	recorded.recorded = true
	recorded.inside = nested.In(folder, folders.All())
	return recorded, nil
}

func (s *store) placeAt(
	rel string,
) (place, error) {
	path, err := s.underNamespaces(rel)
	return place{rel: rel, path: path}, err
}

func (s *store) underNamespaces(
	rel string,
) (string, error) {
	base := filepath.Clean(s.namespacesPath)
	path := filepath.Join(base, filepath.FromSlash(rel))
	isInside := strings.HasPrefix(path, base+string(filepath.Separator))
	if !isInside || !folderrecord.IsArrowFolder(rel) {
		return "", ErrInvalidNamespace
	}
	return path, nil
}

func (s *store) isClaimed(
	folders folderrecord.Folders,
	path string,
) (bool, error) {
	for _, folder := range folders.All() {
		claimed, err := s.claimedBy(folder)
		if err != nil {
			return false, fmt.Errorf("recorded folder %s: %w", folder, err)
		}
		if claimed.Includes(path) {
			return true, nil
		}
	}
	return false, nil
}

func (s *store) claimedBy(
	folder string,
) (claim.Claims, error) {
	path, err := s.underNamespaces(folder)
	if err != nil {
		return nil, err
	}
	claimed := claim.Claims{path}
	for range nested.Holders(folder) {
		path = filepath.Dir(path)
		claimed = append(claimed, path)
	}
	return claimed, nil
}

func (s *store) earlierPlace(
	folders folderrecord.Folders,
	ns domain.Namespace,
) (earlier place, found bool, err error) {
	for _, rel := range earlierFolderNames(ns) {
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
	isNested := len(nested.Holders(rel)) > 0
	isLeftBehind := isNested && s.foldersAreKept
	if isLeftBehind {
		return place{}, false, nil
	}
	isThere, err := existsExactly(s.namespacesPath, rel)
	if err != nil || !isThere {
		return place{}, false, err
	}
	claimed, err := s.isClaimed(folders, earlier.path)
	if err != nil || claimed {
		return place{}, false, err
	}
	if isNested {
		return place{}, false, ErrFoldersNotKept
	}
	return earlier, true, nil
}

func (s *store) sparePlace(
	folders folderrecord.Folders,
	usual string,
) (place, error) {
	for n := firstSpare; ; n++ {
		spare, free, err := s.trySpare(folders, fmt.Sprintf("%s%s%d", usual, pathsafe.CutMark, n))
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
	_, err = os.Lstat(spare.path)
	if errors.Is(err, os.ErrNotExist) {
		return spare, true, nil
	}
	if err != nil {
		return place{}, false, fmt.Errorf("look for a free folder name: %w", err)
	}
	return place{}, false, nil
}
