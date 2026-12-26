package shelf

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/yielding"
)

func (s *shelf) bringAppsHome(
	req models.Request,
	entries []domain.ExposeEntry,
) error {
	apps, err := yielding.AppsAside(req.Workdir)
	if err != nil || len(apps) == 0 {
		return err
	}
	for _, entry := range entries {
		if err := s.bringHome(req, entry, apps); err != nil {
			return err
		}
	}
	return nil
}

func (s *shelf) bringHome(
	req models.Request,
	entry domain.ExposeEntry,
	apps []string,
) error {
	candidates, _, err := find(req, s.platform.Desktop, entry)
	if err != nil {
		return fmt.Errorf("look for %s: %w", entry.Name, err)
	}
	if slices.ContainsFunc(candidates, isThere) {
		return nil
	}
	for _, app := range apps {
		home := homeOf(req.Workdir, entry, candidates, filepath.Base(app))
		if home == "" {
			continue
		}
		if err := s.moveHome(app, home); err != nil {
			return err
		}
	}
	return nil
}

func isThere(
	c models.Candidate,
) bool {
	_, err := os.Lstat(c.Target)
	return err == nil
}

func homeOf(
	workdir string,
	entry domain.ExposeEntry,
	candidates []models.Candidate,
	app string,
) string {
	if entry.Path == domain.ExposeAuto {
		return filepath.Join(workdir, app)
	}
	for _, c := range candidates {
		if strings.TrimSuffix(c.Name, models.BundleExt)+models.BundleExt == app {
			return c.Target
		}
	}
	return ""
}

func (s *shelf) moveHome(
	app string,
	home string,
) error {
	if _, err := os.Lstat(home); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if _, err := os.Lstat(app); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(home), 0o750); err != nil {
		return fmt.Errorf("make room for %s: %w", home, err)
	}
	if err := s.host.Rename(app, home); err != nil {
		return fmt.Errorf("move %s: %w", home, err)
	}
	return nil
}
