package shelf

import (
	"context"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/discover"
)

func (s *shelf) Own(
	ctx context.Context,
	workdir string,
) []string {
	own := []string{resolved(workdir)}
	app, err := s.AppEntry(ctx, workdir)
	if err != nil {
		return own
	}
	return append(own, resolved(app))
}

func resolved(
	path string,
) string {
	found, err := filepath.EvalSymlinks(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return found
}

func (s *shelf) Expected(
	ctx context.Context,
	workdir string,
	desktop []domain.ExposeEntry,
) []string {
	programs := s.Programs(ctx, workdir, desktop)
	if app, err := s.AppEntry(ctx, workdir); err == nil {
		programs = append(programs, app)
	}
	l, err := s.host.Layout()
	if err != nil {
		return programs
	}
	for _, target := range discover.Targets(l, workdir, desktop) {
		program, err := appExecutable(target)
		if err != nil {
			continue
		}
		programs = append(programs, program)
	}
	return programs
}
