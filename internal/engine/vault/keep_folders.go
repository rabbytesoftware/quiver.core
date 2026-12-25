package vault

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

type Keeping interface {
	OrderRemoval(
		ctx context.Context,
		ns domain.Namespace,
	) error
	KeepFolders(
		ctx context.Context,
		used []domain.Namespace,
		unknown []domain.Namespace,
	) error
	FinishRemovals(
		ctx context.Context,
		catalog []domain.Namespace,
	) error
}

func (s *store) KeepFolders(
	ctx context.Context,
	used []domain.Namespace,
	unknown []domain.Namespace,
) error {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err := s.folders.Change(ctx, func(folders *folderrecord.Folders) (bool, error) {
		s.unsure = make(map[domain.Namespace]bool)
		kept := s.keepEach(folders, used, isInsideAnother)
		kept += s.keepEach(folders, used, holdsAnother)
		s.doubtEach(*folders, unknown)
		return folders.IsNew || kept > 0, nil
	})
	if err != nil {
		return fmt.Errorf("vault: keep folders: %w", err)
	}
	s.foldersAreKept = true
	return nil
}

func isInsideAnother(
	_ folderrecord.Folders,
	folder string,
) bool {
	return len(nested.Holders(folder)) > 0
}

func holdsAnother(
	folders folderrecord.Folders,
	folder string,
) bool {
	return len(nested.In(folder, folders.All())) > 0
}

func (s *store) keepEach(
	folders *folderrecord.Folders,
	rows []domain.Namespace,
	isKept func(
		folders folderrecord.Folders,
		folder string,
	) bool,
) (kept int) {
	for _, ns := range rows {
		folder, isFound := s.earlierOf(*folders, ns, isKept)
		canRecord := isFound && folderrecord.IsVersionFolder(folder)
		if !canRecord || isTaken(*folders, ns, folder) {
			continue
		}
		folders.Give(ns, folderrecord.Entry{Folder: folder})
		kept++
	}
	return kept
}

func (s *store) doubtEach(
	folders folderrecord.Folders,
	rows []domain.Namespace,
) {
	for _, ns := range rows {
		_, isNested := s.earlierOf(folders, ns, isInsideAnother)
		_, isHolder := s.earlierOf(folders, ns, holdsAnother)
		if !isNested && !isHolder {
			continue
		}
		slog.Warn("vault: it isn't known whether this arrow has files in a folder, it isn't touched until the next start",
			"ns", ns)
		s.unsure[ns] = true
	}
}

func (s *store) earlierOf(
	folders folderrecord.Folders,
	ns domain.Namespace,
	isKept func(
		folders folderrecord.Folders,
		folder string,
	) bool,
) (folder string, isFound bool) {
	folder, isFound, err := s.lookForEarlier(folders, ns, isKept)
	if err != nil {
		slog.Warn("vault: a folder can't be looked at, its arrow waits for the next start", "ns", ns, "err", err)
		s.unsure[ns] = true
	}
	return folder, isFound
}

func (s *store) lookForEarlier(
	folders folderrecord.Folders,
	ns domain.Namespace,
	isKept func(
		folders folderrecord.Folders,
		folder string,
	) bool,
) (folder string, isFound bool, err error) {
	_, isRecorded := folders.Rows[ns]
	_, isOrdered := folders.OrderedFor(ns)
	if isRecorded || isOrdered || !folderrecord.IsArrowFolder(pathsafe.Folder(ns)) {
		return "", false, nil
	}
	isOther := func(name string) bool { return !isKept(folders, name) }
	if len(slices.DeleteFunc(folderNames(ns), isOther)) == 0 {
		return "", false, nil
	}
	for _, candidate := range slices.DeleteFunc(s.ownNames(ns), isOther) {
		isFound, err := existsExactly(s.namespacesPath, candidate)
		if err != nil || isFound {
			return candidate, isFound, err
		}
	}
	return "", false, nil
}

func (s *store) ownNames(
	ns domain.Namespace,
) []string {
	usual := pathsafe.Folder(ns)
	isThere, err := existsExactly(s.namespacesPath, usual)
	if err == nil && isThere {
		return []string{usual}
	}
	return folderNames(ns)
}

func isTaken(
	folders folderrecord.Folders,
	ns domain.Namespace,
	folder string,
) bool {
	taken := slices.IndexFunc(folders.All(), func(recorded string) bool { return strings.EqualFold(recorded, folder) })
	if taken < 0 {
		return false
	}
	slog.Warn("vault: the folder with this arrow's name is recorded for another, it gets one of its own",
		"ns", ns, "folder", folder, "recorded", folders.All()[taken])
	return true
}
