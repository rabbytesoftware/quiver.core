package shelf

import (
	"context"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/discover"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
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
	req := models.Request{Layout: l, Workdir: filepath.Clean(workdir)}
	for _, entry := range desktop {
		programs = appendDeclared(programs, req, entry)
	}
	return programs
}

func appendDeclared(
	programs []string,
	req models.Request,
	entry domain.ExposeEntry,
) []string {
	if entry.Path == domain.ExposeAuto {
		return programs
	}
	found, reason, err := discover.Declared(req, entry)
	if err != nil || reason != "" {
		return programs
	}
	program, err := appExecutable(found[0].Target)
	if err != nil {
		return programs
	}
	return append(programs, program)
}
