package vault

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
)

func (s *store) KeepFolders(
	_ context.Context,
	rows []domain.Namespace,
) error {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err := s.folders.Change(func(folders *folderrecord.Folders) (bool, error) {
		if folders.NestedKept {
			return false, nil
		}
		err := errors.Join(
			s.keepEach(*folders, rows, isNested),
			s.keepEach(*folders, rows, holdsNested),
		)
		folders.NestedKept = true
		return true, err
	})
	if err != nil {
		return fmt.Errorf("vault: keep folders: %w", err)
	}
	return nil
}

func isNested(
	_ folderrecord.Folders,
	found place,
) bool {
	return found.nested && !found.recorded
}

func holdsNested(
	folders folderrecord.Folders,
	found place,
) bool {
	return !found.recorded && len(nested.In(found.rel, recordedFolders(folders))) > 0
}

func (s *store) keepEach(
	folders folderrecord.Folders,
	rows []domain.Namespace,
	isKept func(folders folderrecord.Folders, found place) bool,
) error {
	for _, ns := range rows {
		found, err := s.lookUp(folders, ns)
		hasNoFolder := errors.Is(err, ErrWorkDirCollision) || errors.Is(err, ErrInvalidNamespace)
		if hasNoFolder || (err == nil && !isKept(folders, found)) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", ns, err)
		}
		keepFolder(folders, ns, found.rel)
	}
	return nil
}

func keepFolder(
	folders folderrecord.Folders,
	ns domain.Namespace,
	folder string,
) {
	isTaken := slices.ContainsFunc(recordedFolders(folders), func(recorded string) bool {
		return strings.EqualFold(recorded, folder)
	})
	if isTaken {
		slog.Warn("vault: its folder and a recorded one differ only in case, it gets a new one",
			"ns", ns, "folder", folder)
		return
	}
	folders.Rows[ns] = folderrecord.Entry{Folder: folder}
}
