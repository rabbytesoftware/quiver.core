package folderrecord

import (
	"context"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	holdExt = ".locks"
	holds   = 16
)

func (r *folderRecord) Hold(
	ctx context.Context,
	rows ...domain.Namespace,
) (release func(), err error) {
	dir := r.path + holdExt
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("folder record: hold: %w", err)
	}
	held, err := lockEach(ctx, dir, holdNames(rows))
	if err != nil {
		held.release()
		return nil, fmt.Errorf("folder record: hold: %w", err)
	}
	return held.release, nil
}

func lockEach(
	ctx context.Context,
	dir string,
	names []string,
) (held heldLocks, err error) {
	for _, name := range names {
		lock, err := filelock.Hold(ctx, filepath.Join(dir, name))
		if err != nil {
			return held, err
		}
		held = append(held, lock)
	}
	return held, nil
}

func holdNames(
	rows []domain.Namespace,
) []string {
	names := make([]string, len(rows))
	for i, ns := range rows {
		digest := fnv.New32a()
		_, _ = digest.Write([]byte(ns))
		names[i] = strconv.Itoa(int(digest.Sum32() % holds))
	}
	slices.Sort(names)
	return slices.Compact(names)
}
