package vault

import (
	"context"
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

func (s *store) Rehome(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if !namesRow(from) || !namesRow(to) {
		return ErrInvalidNamespace
	}
	if from == to {
		return nil
	}
	release, err := s.holdFolders(from, to)
	if err != nil {
		return err
	}
	defer release()
	if err := s.moveFolder(from, to); err != nil {
		return fmt.Errorf("vault: rehome %s to %s: %w", from, to, err)
	}
	return nil
}

func namesRow(
	ns domain.Namespace,
) bool {
	return ns.Validate() == nil && ns.Ref() != ""
}

func (s *store) moveFolder(
	from domain.Namespace,
	to domain.Namespace,
) error {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	replaced := place{}
	err := s.folders.Change(func(folders *folderrecord.Folders) (changed bool, err error) {
		replaced, changed, err = s.giveFolder(*folders, from, to)
		return changed, err
	})
	if err == nil && replaced.path != "" {
		removeIfEmpty(replaced.path)
	}
	return err
}

func (s *store) giveFolder(
	folders folderrecord.Folders,
	from domain.Namespace,
	to domain.Namespace,
) (replaced place, given bool, err error) {
	leaving, fromHasFiles, err := s.lookInto(folders, from)
	if err != nil {
		return place{}, false, err
	}
	movedBefore := folders.Rows[to].MovedFrom == from
	if movedBefore && !fromHasFiles {
		return place{}, false, nil
	}
	replaced, toKeepsFiles, err := s.lookIntoNew(folders, to)
	if err != nil {
		return place{}, false, err
	}
	if movedBefore || toKeepsFiles {
		return place{}, false, ErrWorkDirTaken
	}
	delete(folders.Rows, from)
	folders.Rows[to] = folderrecord.Entry{Folder: leaving.rel, MovedFrom: from}
	return replaced, true, nil
}

func (s *store) lookIntoNew(
	folders folderrecord.Folders,
	to domain.Namespace,
) (replaced place, keepsFiles bool, err error) {
	if folders.Rows[to].Removing {
		return place{}, false, nil
	}
	replaced, hasFiles, err := s.lookInto(folders, to)
	if errors.Is(err, ErrWorkDirCollision) {
		return place{}, false, nil
	}
	return replaced, hasFiles && replaced.recorded, err
}

func (s *store) lookInto(
	folders folderrecord.Folders,
	ns domain.Namespace,
) (found place, hasFiles bool, err error) {
	found, err = s.placeOf(folders, ns)
	if err != nil {
		return place{}, false, err
	}
	hasFiles, err = found.inside.HasOthers(found.path, isFinderFile)
	return found, hasFiles, err
}
