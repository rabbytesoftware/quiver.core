package holding

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	installedFile = "installed.json"
	targetFile    = "target.json"
	unfinished    = ".new"
	folderMode    = 0o750
	fileMode      = 0o600
)

type Manifests interface {
	KeepInstalled(
		ns domain.Namespace,
		installed manifest.Fetched,
	) error
	Installed(
		ns domain.Namespace,
		release domain.Available,
	) *manifest.Fetched
	KeepTarget(
		ns domain.Namespace,
		target manifest.Fetched,
	) error
	Target(
		ns domain.Namespace,
		release domain.Available,
	) *manifest.Fetched
}

type manifests struct {
	folderOf func(
		ns domain.Namespace,
	) string
	writing sync.Mutex
}

func (m *manifests) KeepInstalled(
	ns domain.Namespace,
	installed manifest.Fetched,
) error {
	return m.keep(m.folderOf(ns), installedFile, installed)
}

func (m *manifests) Installed(
	ns domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	return keptAt(filepath.Join(m.folderOf(ns), installedFile), release)
}

func (m *manifests) KeepTarget(
	ns domain.Namespace,
	target manifest.Fetched,
) error {
	return m.keep(m.folderOf(ns), targetFile, target)
}

func (m *manifests) Target(
	ns domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	return keptAt(filepath.Join(m.folderOf(ns), targetFile), release)
}

func (m *manifests) keep(
	folder string,
	name string,
	fetched manifest.Fetched,
) error {
	content, err := json.Marshal(fetched)
	if err != nil {
		return fmt.Errorf("keep %s: %w", name, err)
	}
	m.writing.Lock()
	defer m.writing.Unlock()
	path := filepath.Join(folder, name)
	err = os.MkdirAll(folder, folderMode)
	if err == nil {
		err = os.WriteFile(path+unfinished, content, fileMode)
	}
	if err == nil {
		err = os.Rename(path+unfinished, path)
	}
	if err != nil {
		return fmt.Errorf("%w: keep %s: %w", apperrors.ErrDownloadFailed, name, err)
	}
	return nil
}

func keptAt(
	path string,
	release domain.Available,
) *manifest.Fetched {
	content, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var kept manifest.Fetched
	if err == nil {
		err = json.Unmarshal(content, &kept)
	}
	if err != nil {
		slog.Warn("download folder: a kept manifest cannot be read", "path", path, "err", err)
		return nil
	}
	if kept.Arrow == nil || kept.Release != release {
		return nil
	}
	return &kept
}

func clearManifests(
	folder string,
) error {
	info, err := os.Lstat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("clear the kept manifests: %w", err)
	}
	if !info.IsDir() {
		return nil
	}
	return errors.Join(
		removed(filepath.Join(folder, installedFile)),
		removed(filepath.Join(folder, installedFile+unfinished)),
		removed(filepath.Join(folder, targetFile)),
		removed(filepath.Join(folder, targetFile+unfinished)),
	)
}

func removed(
	path string,
) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clear the kept manifests: %w", err)
	}
	return nil
}
