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
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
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
	ForgetInstalled(
		ns domain.Namespace,
	) error
	Unrestored() []domain.Namespace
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
	root    string
	writing sync.Mutex
}

func (m *manifests) folderOf(
	ns domain.Namespace,
) string {
	return filepath.Join(m.root, vault.FolderName(ns))
}

func (m *manifests) KeepInstalled(
	ns domain.Namespace,
	installed manifest.Fetched,
) error {
	if m.Installed(ns, installed.Release) != nil {
		return nil
	}
	return m.keep(m.folderOf(ns), installedFile, installed)
}

func (m *manifests) Installed(
	ns domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	return keptAt(filepath.Join(m.folderOf(ns), installedFile), release)
}

func (m *manifests) ForgetInstalled(
	ns domain.Namespace,
) error {
	return cleared(m.folderOf(ns), installedFile)
}

func (m *manifests) Unrestored() []domain.Namespace {
	paths, err := filepath.Glob(filepath.Join(m.root, "*", installedFile))
	if err != nil {
		slog.Warn("download folder: the kept manifests cannot be listed", "root", m.root, "err", err)
		return nil
	}
	unrestored := make([]domain.Namespace, 0, len(paths))
	for _, path := range paths {
		kept := readAt(path)
		if kept == nil || m.folderOf(kept.Arrow.Namespace) != filepath.Dir(path) {
			continue
		}
		unrestored = append(unrestored, kept.Arrow.Namespace)
	}
	return unrestored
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
	kept := readAt(path)
	if kept == nil || kept.Release != release {
		return nil
	}
	return kept
}

func readAt(
	path string,
) *manifest.Fetched {
	content, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	kept := manifest.Fetched{}
	if err == nil {
		err = json.Unmarshal(content, &kept)
	}
	if err != nil {
		slog.Warn("download folder: a kept manifest cannot be read", "path", path, "err", err)
		return nil
	}
	if kept.Arrow == nil {
		return nil
	}
	return &kept
}

func cleared(
	folder string,
	name string,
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
		removed(filepath.Join(folder, name)),
		removed(filepath.Join(folder, name+unfinished)),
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
