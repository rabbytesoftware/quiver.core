package download

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	partialSuffix = ".part"
	markSuffix    = ".mark"
	sealSuffix    = ".seal"
	sealMode      = 0o600
)

type heldFile struct {
	folder   string
	url      string
	checksum string
}

func (f heldFile) path() string {
	name := sha256.Sum256([]byte(f.url + "\n" + f.checksum))
	return filepath.Join(f.folder, hex.EncodeToString(name[:]))
}

func (f heldFile) partial() string {
	return f.path() + partialSuffix
}

func (f heldFile) received() (int64, *int64) {
	size, whole := f.whole()
	if whole {
		return size, &size
	}
	info, err := os.Stat(f.partial())
	if err != nil {
		return 0, nil
	}
	return info.Size(), nil
}

func (f heldFile) whole() (int64, bool) {
	info, err := os.Stat(f.path())
	if err != nil {
		return 0, false
	}
	seal, err := os.ReadFile(filepath.Clean(f.path() + sealSuffix))
	if err != nil || string(seal) != sealOf(info) {
		return 0, false
	}
	return info.Size(), true
}

func (f heldFile) keep() error {
	info, err := os.Stat(f.partial())
	if err != nil {
		return fmt.Errorf("download: keep: %w", err)
	}
	if err := os.WriteFile(f.path()+sealSuffix, []byte(sealOf(info)), sealMode); err != nil {
		return fmt.Errorf("download: keep: %w", err)
	}
	if err := os.Rename(f.partial(), f.path()); err != nil {
		return fmt.Errorf("download: keep: %w", err)
	}
	_ = os.Remove(f.partial() + markSuffix)
	return nil
}

func (f heldFile) discard() {
	_ = os.Remove(f.partial())
	_ = os.Remove(f.partial() + markSuffix)
}

func (f heldFile) placeAt(
	staged string,
) (bool, error) {
	if err := os.Link(f.path(), staged); err == nil {
		return false, nil
	}
	if err := copyFile(f.path(), staged); err != nil {
		return false, fmt.Errorf("download: take the held file: %w", err)
	}
	return true, nil
}

func sealOf(
	info fs.FileInfo,
) string {
	return fmt.Sprintf("%d %d", info.Size(), info.ModTime().UnixNano())
}

func copyFile(
	from string,
	to string,
) error {
	source, err := os.Open(filepath.Clean(from))
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	target, err := os.Create(filepath.Clean(to))
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	if closeErr := target.Close(); err == nil {
		err = closeErr
	}
	return err
}
