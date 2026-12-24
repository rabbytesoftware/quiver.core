package folderrecord

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	filename   = "folders.json"
	backupExt  = ".bak"
	lockExt    = ".lock"
	unfinished = filename + ".*.tmp"
)

type FolderRecord interface {
	Read() (map[domain.Namespace]Entry, error)
	Change(
		change func(entries map[domain.Namespace]Entry) (bool, error),
	) error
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

func (r *folderRecord) Read() (map[domain.Namespace]Entry, error) {
	data, err := readFile(r.path)
	if errors.Is(err, os.ErrNotExist) && !r.hasBackup() {
		return map[domain.Namespace]Entry{}, nil
	}
	if err != nil {
		return nil, r.unreadable(err)
	}
	entries, err := decode(data)
	if err != nil {
		return nil, r.unreadable(err)
	}
	return entries, nil
}

func (r *folderRecord) hasBackup() bool {
	_, err := os.Lstat(r.backup)
	return !errors.Is(err, os.ErrNotExist)
}

func (r *folderRecord) unreadable(
	cause error,
) error {
	return &UnreadableError{Path: r.path, Backup: r.backup, Cause: cause}
}

func (r *folderRecord) Change(
	change func(entries map[domain.Namespace]Entry) (bool, error),
) error {
	if err := os.MkdirAll(r.folder, 0o700); err != nil {
		return fmt.Errorf("folder record: make folder: %w", err)
	}
	unlock, err := lock(r.path + lockExt)
	if err != nil {
		return fmt.Errorf("folder record: lock: %w", err)
	}
	defer unlock()

	entries, err := r.Read()
	if err != nil {
		return err
	}
	if err := r.keepCopy(); err != nil {
		return fmt.Errorf("folder record: %w", err)
	}
	changed, err := change(entries)
	if err != nil || !changed {
		return err
	}
	if err := r.replace(entries); err != nil {
		return fmt.Errorf("folder record: %w", err)
	}
	return nil
}

func (r *folderRecord) keepCopy() error {
	current, err := readFile(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	copied, err := readFile(r.backup)
	if err == nil && bytes.Equal(copied, current) {
		return nil
	}
	return r.writeCopy(current)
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
	entries map[domain.Namespace]Entry,
) error {
	data, err := encode(entries)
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
	left, _ := filepath.Glob(filepath.Join(r.folder, unfinished))
	for _, path := range left {
		_ = os.Remove(path)
	}
}

func (r *folderRecord) write(
	path string,
	data []byte,
) error {
	file, err := os.CreateTemp(r.folder, unfinished)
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
