package vault

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/claim"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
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
	release, err := s.holdFolders(ctx, ns)
	if err != nil {
		return err
	}
	defer release()
	ordered, err := s.orderRemoval(ctx, ns)
	if err != nil || len(ordered) == 0 {
		return err
	}
	rows, err := catalog(ctx)
	if err != nil {
		return fmt.Errorf("vault: who else may own the folder of %s: %w", ns, err)
	}
	failures := make([]error, 0, len(ordered))
	for _, removal := range ordered {
		failures = append(failures, s.finishRemoval(ctx, removal, rows))
	}
	return errors.Join(failures...)
}

func (s *store) FinishRemovals(
	ctx context.Context,
	catalog []domain.Namespace,
) error {
	folders, err := s.readFolders()
	if err != nil || len(folders.Removals) == 0 {
		return err
	}
	if err := s.dropOrders(ctx, catalog); err != nil {
		return err
	}
	failures := make([]error, 0, len(folders.Removals))
	for _, removal := range folders.Removals {
		failures = append(failures, s.finishHeld(ctx, removal, catalog))
	}
	return errors.Join(failures...)
}

func (s *store) finishHeld(
	ctx context.Context,
	removal folderrecord.Removal,
	catalog []domain.Namespace,
) error {
	release, err := s.holdFolders(ctx, removal.Row)
	if err != nil {
		return err
	}
	defer release()
	return s.finishRemoval(ctx, removal, catalog)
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

func (s *store) finishRemoval(
	ctx context.Context,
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
	return s.forgetRemoval(ctx, removal)
}

func (s *store) removeOwn(
	removal folderrecord.Removal,
	path string,
	recorded claim.Claims,
	named claim.Claims,
) (left claim.Claims, err error) {
	others := slices.Concat(recorded, named)
	isAnothers := others.Includes(path) || (removal.Unproven && others.Covers(path))
	if isAnothers {
		return claim.Claims{path}, nil
	}
	if err := others.RemoveOthers(path); err != nil {
		return nil, err
	}
	s.removeEmpty(path)
	return slices.DeleteFunc(claim.OnDisk(named.Inside(path)), func(folder string) bool {
		return recorded.Includes(folder) || recorded.Covers(folder)
	}), nil
}

func (s *store) removeReplaced(
	ctx context.Context,
	ns domain.Namespace,
	folder string,
	catalog func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) {
	rows, catalogErr := catalog(ctx)
	folders, recordErr := s.readFolders()
	if err := errors.Join(catalogErr, recordErr); err != nil {
		slog.WarnContext(ctx, "vault: an empty folder stays, it isn't known who else may own it", "ns", ns, "folder", folder, "err", err)
		return
	}
	others := slices.Concat(s.recordedIn(folders), s.namedIn(rows, ns))
	if others.Includes(folder) {
		return
	}
	removeIfEmpty(folder)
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
		names = append(names, folderNames(ns)...)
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
	ctx context.Context,
	removal folderrecord.Removal,
) error {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err := s.folders.Change(ctx, func(folders *folderrecord.Folders) (bool, error) {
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

func removeIfEmpty(
	dir string,
) bool {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	hasFiles, err := nested.Inside{}.HasOthers(dir, isFinderFile)
	if err != nil || hasFiles {
		return false
	}
	removeFinderFiles(dir)
	return os.Remove(dir) == nil
}

func removeFinderFiles(
	dir string,
) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !isFinderFile(entry.Name()) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}
