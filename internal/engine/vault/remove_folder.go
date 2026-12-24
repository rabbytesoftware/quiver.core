package vault

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/claim"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

func (s *store) DeleteWorkDir(
	ctx context.Context,
	ns domain.Namespace,
	catalog func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) error {
	if err := ns.Validate(); err != nil {
		return ErrInvalidNamespace
	}
	release, err := s.holdFolders(ns)
	if err != nil {
		return err
	}
	defer release()
	ordered, err := s.orderRemoval(ns)
	if err != nil || len(ordered) == 0 {
		return err
	}
	rows, err := catalog(ctx)
	if err != nil {
		return fmt.Errorf("vault: who else may own the folder of %s: %w", ns, err)
	}
	failures := make([]error, 0, len(ordered))
	for _, removal := range ordered {
		failures = append(failures, s.finishRemoval(removal, rows))
	}
	return errors.Join(failures...)
}

func (s *store) FinishRemovals(
	_ context.Context,
	catalog []domain.Namespace,
) error {
	folders, err := s.readFolders()
	if err != nil {
		return err
	}
	failures := make([]error, 0, len(folders.Removals))
	for _, removal := range folders.Removals {
		failures = append(failures, s.finishHeld(removal, catalog))
	}
	return errors.Join(failures...)
}

func (s *store) finishHeld(
	removal folderrecord.Removal,
	catalog []domain.Namespace,
) error {
	release, err := s.holdFolders(removal.Row)
	if err != nil {
		return err
	}
	defer release()
	return s.finishRemoval(removal, catalog)
}

func (s *store) readFolders() (folderrecord.Folders, error) {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	folders, err := s.folders.Read()
	if err != nil {
		return folderrecord.Folders{}, fmt.Errorf("vault: %w", err)
	}
	return folders, nil
}

func (s *store) orderRemoval(
	ns domain.Namespace,
) (ordered []folderrecord.Removal, err error) {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err = s.folders.Change(func(folders *folderrecord.Folders) (isChanged bool, err error) {
		ordered, isChanged, err = s.orderIn(folders, ns)
		return isChanged, err
	})
	if err != nil {
		return nil, fmt.Errorf("vault: %w", err)
	}
	return ordered, nil
}

func (s *store) orderIn(
	folders *folderrecord.Folders,
	ns domain.Namespace,
) (ordered []folderrecord.Removal, isChanged bool, err error) {
	found, err := s.removalsOf(*folders, ns)
	if err != nil {
		return nil, false, err
	}
	_, isRecorded := folders.Rows[ns]
	delete(folders.Rows, ns)
	for _, removal := range found {
		folders.Order(removal)
	}
	isOfAnother := func(removal folderrecord.Removal) bool { return removal.Row != ns }
	return slices.DeleteFunc(slices.Clone(folders.Removals), isOfAnother), isRecorded || len(found) > 0, nil
}

func (s *store) removalsOf(
	folders folderrecord.Folders,
	ns domain.Namespace,
) ([]folderrecord.Removal, error) {
	found, err := s.lookUp(folders, ns)
	if errors.Is(err, ErrFoldersNotKept) {
		return s.unprovenRemovals(ns), nil
	}
	hasNoFolder := errors.Is(err, ErrWorkDirCollision) || found.removing || found.spare
	if hasNoFolder {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	removals := []folderrecord.Removal{{Folder: found.rel, Row: ns, MovedFrom: folders.Rows[ns].MovedFrom}}
	usual, isLeft, err := s.leftUnderItsName(folders, ns)
	if err != nil {
		return nil, err
	}
	if isLeft {
		removals = append(removals, folderrecord.Removal{Folder: usual, Row: ns})
	}
	return slices.DeleteFunc(removals, s.isGone), nil
}

func (s *store) leftUnderItsName(
	folders folderrecord.Folders,
	ns domain.Namespace,
) (usual string, isLeft bool, err error) {
	usual = pathsafe.Folder(ns)
	path, err := s.underNamespaces(usual)
	if err != nil {
		return "", false, err
	}
	isClaimed, err := s.isClaimed(folders, path)
	return usual, !isClaimed && hasExactEntry(path), err
}

func (s *store) unprovenRemovals(
	ns domain.Namespace,
) []folderrecord.Removal {
	folders := pathsafe.Folders(ns)
	removals := make([]folderrecord.Removal, len(folders))
	for i, folder := range folders {
		removals[i] = folderrecord.Removal{Folder: folder, Row: ns, Unproven: true}
	}
	return slices.DeleteFunc(removals, s.isGone)
}

func (s *store) isGone(
	removal folderrecord.Removal,
) bool {
	return !exists(filepath.Join(s.namespacesPath, filepath.FromSlash(removal.Folder)))
}

func (s *store) finishRemoval(
	removal folderrecord.Removal,
	catalog []domain.Namespace,
) error {
	folders, err := s.readFolders()
	if err != nil {
		return err
	}
	isBack := slices.Contains(catalog, removal.Row)
	if isBack || !slices.Contains(folders.Removals, removal) {
		return nil
	}
	path, err := s.underNamespaces(removal.Folder)
	if err != nil {
		return err
	}
	left, err := s.removeOwn(removal, path, s.recordedIn(folders), s.namedIn(catalog, removal.MovedFrom))
	if err != nil {
		return fmt.Errorf("workdir delete %s: %w", removal.Row, err)
	}
	if len(left) > 0 {
		slog.Warn("vault: a folder stays, another arrow may own it", "ns", removal.Row, "folders", left)
		return nil
	}
	return s.forgetRemoval(removal)
}

func (s *store) removeOwn(
	removal folderrecord.Removal,
	path string,
	recorded claim.Claims,
	named claim.Claims,
) (left claim.Claims, err error) {
	others := slices.Concat(recorded, named)
	isAnothers := others.Take(path) || (removal.Unproven && others.Hold(path))
	if isAnothers {
		return claim.Claims{path}, nil
	}
	if err := others.RemoveOthers(path); err != nil {
		return nil, err
	}
	s.removeEmpty(path)
	return slices.DeleteFunc(claim.OnDisk(named.Inside(path)), func(folder string) bool {
		return recorded.Take(folder) || recorded.Hold(folder)
	}), nil
}

func (s *store) recordedIn(
	folders folderrecord.Folders,
) claim.Claims {
	names := make([]string, 0, len(folders.Rows))
	for _, entry := range folders.Rows {
		names = append(names, entry.Folder)
	}
	return s.onDisk(names)
}

func (s *store) namedIn(
	catalog []domain.Namespace,
	giver domain.Namespace,
) claim.Claims {
	names := []string{}
	for _, ns := range catalog {
		if ns == giver {
			continue
		}
		names = append(names, pathsafe.Folders(ns)...)
	}
	return s.onDisk(names)
}

func (s *store) onDisk(
	folders []string,
) claim.Claims {
	paths := make([]string, 0, len(folders))
	for _, folder := range folders {
		path, err := s.underNamespaces(folder)
		if err != nil {
			continue
		}
		paths = append(paths, path)
	}
	return claim.OnDisk(paths)
}

func (s *store) forgetRemoval(
	removal folderrecord.Removal,
) error {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err := s.folders.Change(func(folders *folderrecord.Folders) (bool, error) {
		folders.Forget(removal.Folder)
		return true, nil
	})
	if err != nil {
		return fmt.Errorf("vault: %w", err)
	}
	return nil
}

func (s *store) removeEmpty(
	dir string,
) {
	if !exists(dir) {
		dir = filepath.Dir(dir)
	}
	for dir != s.namespacesPath && removeIfEmpty(dir) {
		dir = filepath.Dir(dir)
	}
}
