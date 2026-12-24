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
		replaced, changed, err = s.giveFolder(folders, from, to)
		return changed, err
	})
	if err == nil && replaced.path != "" {
		removeIfEmpty(replaced.path)
	}
	return err
}

func (s *store) giveFolder(
	folders *folderrecord.Folders,
	from domain.Namespace,
	to domain.Namespace,
) (replaced place, given bool, err error) {
	leaving, fromHasFiles, err := s.lookInto(*folders, from)
	if err != nil {
		return place{}, false, err
	}
	movedBefore := folders.Rows[to].MovedFrom == from
	if movedBefore && !fromHasFiles {
		return place{}, false, nil
	}
	replaced, toHasFiles, err := s.lookInto(*folders, to)
	hasNoFolder := errors.Is(err, ErrWorkDirCollision)
	if err != nil && !hasNoFolder {
		return place{}, false, err
	}
	keepsFiles := toHasFiles && replaced.recorded && !replaced.removing
	if movedBefore || keepsFiles {
		return place{}, false, ErrWorkDirTaken
	}
	delete(folders.Rows, from)
	folders.Give(to, folderrecord.Entry{Folder: leaving.rel, MovedFrom: from})
	return replaced, true, nil
}

func (s *store) lookInto(
	folders folderrecord.Folders,
	ns domain.Namespace,
) (found place, hasFiles bool, err error) {
	found, err = s.lookUp(folders, ns)
	if err != nil {
		return place{}, false, err
	}
	hasFiles, err = found.inside.HasOthers(found.path, isFinderFile)
	return found, hasFiles, err
}
