package vault

import (
	"context"
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

type Moving interface {
	MovedFolders() (map[domain.Namespace]domain.Namespace, error)
	Rehome(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
		catalog func(
			ctx context.Context,
		) ([]domain.Namespace, error),
	) error
}

func (s *store) Rehome(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
	catalog func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) error {
	if !namesRow(from) || !namesRow(to) {
		return ErrInvalidNamespace
	}
	if from == to {
		return nil
	}
	release, err := s.holdFolders(ctx, from, to)
	if err != nil {
		return err
	}
	defer release()
	replaced, err := s.moveFolder(ctx, from, to)
	if err != nil {
		return fmt.Errorf("vault: rehome %s to %s: %w", from, to, err)
	}
	if replaced.path != "" {
		s.removeReplaced(ctx, to, replaced.path, catalog)
	}
	return nil
}

func namesRow(
	ns domain.Namespace,
) bool {
	return ns.Validate() == nil && ns.Ref() != ""
}

func (s *store) moveFolder(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) (replaced place, err error) {
	s.foldersMu.Lock()
	defer s.foldersMu.Unlock()
	err = s.folders.Change(ctx, func(folders *folderrecord.Folders) (changed bool, err error) {
		replaced, changed, err = s.giveFolder(folders, from, to)
		return changed, err
	})
	return replaced, err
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

func (s *store) MovedFolders() (map[domain.Namespace]domain.Namespace, error) {
	folders, err := s.readFolders()
	if err != nil {
		return nil, fmt.Errorf("vault: moved folders: %w", err)
	}
	moved := map[domain.Namespace]domain.Namespace{}
	for row, entry := range folders.Rows {
		if entry.MovedFrom == "" {
			continue
		}
		moved[row] = entry.MovedFrom
	}
	return moved, nil
}
