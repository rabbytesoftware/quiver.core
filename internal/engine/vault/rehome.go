package vault

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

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
	locked := []domain.Namespace{from, to}
	slices.Sort(locked)
	for _, ns := range locked {
		lock := s.folderLock(ns)
		lock.Lock()
		defer lock.Unlock()
	}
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
	entries, err := s.folders.Read()
	if err != nil {
		return err
	}
	leaving, fromHasFiles, err := s.lookInto(entries, from)
	if err != nil {
		return err
	}
	replaced, toHasFiles, err := s.lookInto(entries, to)
	if err != nil && !errors.Is(err, ErrWorkDirCollision) {
		return err
	}

	entry, recorded := entries[to]
	movedBefore := entry.MovedFrom == from
	if movedBefore && !fromHasFiles {
		return nil
	}
	if movedBefore || (recorded && toHasFiles) {
		return ErrWorkDirTaken
	}

	delete(entries, from)
	entries[to] = folderrecord.Entry{Folder: leaving.rel, MovedFrom: from}
	if err := s.folders.Replace(entries); err != nil {
		return err
	}
	removeIfEmpty(replaced.path)
	return nil
}

func (s *store) lookInto(
	entries map[domain.Namespace]folderrecord.Entry,
	ns domain.Namespace,
) (found place, hasFiles bool, err error) {
	found, err = s.placeOf(entries, ns)
	if err != nil {
		return place{}, false, err
	}
	hasFiles, err = holdsFiles(found.path)
	return found, hasFiles, err
}

func holdsFiles(
	dir string,
) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look into folder: %w", err)
	}
	return slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
		return !isFinderFile(entry.Name())
	}), nil
}
