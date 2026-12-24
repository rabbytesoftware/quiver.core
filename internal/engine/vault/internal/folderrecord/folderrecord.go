package folderrecord

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	filename      = "folders.json"
	unfinishedExt = ".tmp"
)

type FolderRecord interface {
	Read() (map[domain.Namespace]Entry, error)
	Replace(
		entries map[domain.Namespace]Entry,
	) error
}

type folderRecord struct {
	path string
}

func New(
	namespacesPath string,
) FolderRecord {
	return &folderRecord{path: filepath.Join(namespacesPath, filename)}
}

func (r *folderRecord) Read() (map[domain.Namespace]Entry, error) {
	data, err := os.ReadFile(filepath.Clean(r.path))
	if errors.Is(err, os.ErrNotExist) {
		return map[domain.Namespace]Entry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("folder record: read: %w", err)
	}
	var entries map[domain.Namespace]Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("folder record: read %s: %w", r.path, err)
	}
	if entries == nil {
		return nil, fmt.Errorf("folder record: read %s: it holds no list of folders", r.path)
	}
	return entries, nil
}

func (r *folderRecord) Replace(
	entries map[domain.Namespace]Entry,
) error {
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("folder record: encode: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return fmt.Errorf("folder record: make folder: %w", err)
	}
	unfinished := r.path + unfinishedExt
	if err := writeThrough(unfinished, data); err != nil {
		return fmt.Errorf("folder record: write: %w", err)
	}
	if err := replaceFile(unfinished, r.path); err != nil {
		return fmt.Errorf("folder record: replace: %w", err)
	}
	return nil
}

func writeThrough(
	path string,
	data []byte,
) error {
	file, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	return errors.Join(writeErr, syncErr, closeErr)
}
