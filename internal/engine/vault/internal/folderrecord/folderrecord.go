package folderrecord

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	filename      = "folders.json"
	backupExt     = ".bak"
	lockExt       = ".lock"
	unfinishedExt = ".tmp"

	digestInName = 4
)

type FolderRecord interface {
	Read() (Folders, error)
	Change(
		ctx context.Context,
		change func(
			folders *Folders,
		) (bool, error),
	) error
	Hold(
		ctx context.Context,
		rows ...domain.Namespace,
	) (release func(), err error)
}

type folderRecord struct {
	folder string
	path   string
	backup string
}

func New(
	namespacesPath string,
) FolderRecord {
	path := filepath.Join(namespacesPath, filename)
	return &folderRecord{folder: namespacesPath, path: path, backup: path + backupExt}
}

func (r *folderRecord) Read() (Folders, error) {
	data, err := readFile(r.path)
	if errors.Is(err, os.ErrNotExist) && !r.hasBackup() {
		return Folders{Rows: map[domain.Namespace]Entry{}, IsNew: true}, nil
	}
	if err != nil {
		return Folders{}, r.unreadable(err)
	}
	read, err := decode(data)
	if err != nil {
		return Folders{}, r.unreadable(err)
	}
	return Folders{Rows: read.Folders, Removals: read.Removals}, nil
}

func (r *folderRecord) hasBackup() bool {
	return exists(r.backup)
}

func exists(
	path string,
) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, os.ErrNotExist)
}

func (r *folderRecord) unreadable(
	cause error,
) error {
	return &UnreadableError{Path: r.path, Backup: r.backup, Cause: cause}
}

func (r *folderRecord) Change(
	ctx context.Context,
	change func(
		folders *Folders,
	) (bool, error),
) error {
	if err := os.MkdirAll(r.folder, 0o700); err != nil {
		return fmt.Errorf("folder record: make folder: %w", err)
	}
	hadList := exists(r.path + lockExt)
	held, err := filelock.Hold(ctx, r.path+lockExt)
	if err != nil {
		return fmt.Errorf("folder record: lock: %w", err)
	}
	defer heldLocks{held}.release()

	folders, err := r.Read()
	if err != nil {
		return err
	}
	if folders.IsNew && hadList {
		slog.Warn("folder record: the list of arrow folders and its copy are gone, it starts anew", "list", r.path)
	}
	revision, err := r.keepCopy()
	if err != nil {
		return fmt.Errorf("folder record: %w", err)
	}
	changed, err := change(&folders)
	if err != nil || !changed {
		return err
	}
	if err := r.replace(folders, revision+1); err != nil {
		return fmt.Errorf("folder record: %w", err)
	}
	return nil
}

func (r *folderRecord) keepCopy() (newest int, err error) {
	current, err := readFile(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	newest, _ = revisionOf(current)
	copied, err := readFile(r.backup)
	if err != nil {
		return newest, r.writeCopy(current)
	}
	if bytes.Equal(copied, current) {
		return newest, nil
	}
	revision, isKnown := revisionOf(copied)
	if isKnown && revision < newest {
		return newest, r.writeCopy(current)
	}
	if err := r.keepAside(copied, revision); err != nil {
		return 0, err
	}
	return max(newest, revision), r.writeCopy(current)
}

func revisionOf(
	data []byte,
) (revision int, isKnown bool) {
	read, err := decode(data)
	return read.Revision, err == nil
}

func (r *folderRecord) keepAside(
	newer []byte,
	revision int,
) error {
	digest := sha256.Sum256(newer)
	aside := fmt.Sprintf("%s.%d-%x", r.backup, revision, digest[:digestInName])
	slog.Warn("folder record: an older list was put back, the newer one is kept beside it",
		"list", r.path, "newer", aside)
	if err := r.write(aside, newer); err != nil {
		return fmt.Errorf("keep the newer copy: %w", err)
	}
	return nil
}

func (r *folderRecord) writeCopy(
	data []byte,
) error {
	if err := r.write(r.backup, data); err != nil {
		return fmt.Errorf("write the copy: %w", err)
	}
	return nil
}

func (r *folderRecord) replace(
	folders Folders,
	revision int,
) error {
	data, err := encode(folders, revision)
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}
	r.removeUnfinished()
	if err := r.write(r.path, data); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return r.writeCopy(data)
}

func (r *folderRecord) removeUnfinished() {
	files, err := os.ReadDir(r.folder)
	failures := []error{err}
	for _, file := range files {
		failures = append(failures, r.removeIfUnfinished(file.Name()))
	}
	if err := errors.Join(failures...); err != nil {
		slog.Warn("folder record: remove the unfinished lists", "folder", r.folder, "err", err)
	}
}

func (r *folderRecord) removeIfUnfinished(
	name string,
) error {
	isUnfinished := strings.HasPrefix(name, filename+".") && strings.HasSuffix(name, unfinishedExt)
	if !isUnfinished {
		return nil
	}
	return os.Remove(filepath.Join(r.folder, name))
}

func (r *folderRecord) write(
	path string,
	data []byte,
) error {
	file, err := os.CreateTemp(r.folder, filename+".*"+unfinishedExt)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	err = errors.Join(writeErr, syncErr, closeErr)
	if err == nil {
		err = replaceFile(file.Name(), path)
	}
	if err != nil {
		_ = os.Remove(file.Name())
	}
	return err
}
