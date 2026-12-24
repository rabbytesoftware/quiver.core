package vault

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

func (s *store) OrderRemoval(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := ns.Validate(); err != nil {
		return ErrInvalidNamespace
	}
	release, err := s.holdFolders(ctx, ns)
	if err != nil {
		return err
	}
	defer release()
	_, err = s.orderRemoval(ctx, ns)
	return err
}

func (s *store) orderRemoval(
	ctx context.Context,
	ns domain.Namespace,
) (ordered []folderrecord.Removal, err error) {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err = s.folders.Change(ctx, func(folders *folderrecord.Folders) (isChanged bool, err error) {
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
	folders := folderNames(ns)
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

func (s *store) dropOrders(
	ctx context.Context,
	catalog []domain.Namespace,
) error {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err := s.folders.Change(ctx, func(folders *folderrecord.Folders) (bool, error) {
		return dropListed(folders, catalog), nil
	})
	if err != nil {
		return fmt.Errorf("vault: %w", err)
	}
	return nil
}

func dropListed(
	folders *folderrecord.Folders,
	catalog []domain.Namespace,
) (isChanged bool) {
	isGone := func(removal folderrecord.Removal) bool { return !slices.Contains(catalog, removal.Row) }
	listed := slices.DeleteFunc(slices.Clone(folders.Removals), isGone)
	for _, removal := range listed {
		folders.Drop(removal)
	}
	return len(listed) > 0
}
