package shelf

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

const formerMarker = ".quiver-app-before"

func (s *shelf) Former(
	workdir string,
) []string {
	former := s.formerApps(workdir)
	before, err := markedIn(workdir, formerMarker)
	isGone := err == nil && isMissing(before)
	if !isGone || !workfs.Inside(workdir, before) {
		return former
	}
	return append(former, workfs.Relocate(before, workdir, workfs.Resolved(workdir)))
}

func isMissing(
	path string,
) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

func (s *shelf) clearFormer(
	ctx context.Context,
	workdir string,
) error {
	return workfs.Clear(ctx, s.formerApps(workdir), func(
		_ context.Context,
		_ string,
	) bool {
		return false
	})
}

func (s *shelf) formerApps(
	workdir string,
) []string {
	l, err := s.host.Layout()
	if err != nil {
		return nil
	}
	return workfs.AllResolved(s.platform.Former(l, filepath.Clean(workdir)))
}

func markApp(
	workdir string,
	target string,
) error {
	before, err := markedIn(workdir, appMarker)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("which app it had: %w", err)
	}
	isAnother := err == nil && before != target
	if !isAnother {
		return mark(workdir, appMarker, target)
	}
	if err := mark(workdir, formerMarker, before); err != nil {
		return err
	}
	return mark(workdir, appMarker, target)
}

func mark(
	workdir string,
	marker string,
	target string,
) error {
	return os.WriteFile(filepath.Join(workdir, marker), []byte(target+"\n"), 0o600)
}

func markedIn(
	workdir string,
	marker string,
) (string, error) {
	root, err := os.OpenRoot(workdir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()

	data, err := root.ReadFile(marker)
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(data))), nil
}
