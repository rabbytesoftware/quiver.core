package shelf

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/discover"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/fsguard"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func (s *shelf) Programs(
	_ context.Context,
	workdir string,
	desktop []domain.ExposeEntry,
) []string {
	l, err := s.host.Layout()
	if err != nil {
		return nil
	}
	req := models.Request{Layout: l, Workdir: filepath.Clean(workdir)}
	app, err := appTarget(l, req.Workdir)
	if err != nil {
		return nil
	}

	var programs []string
	for i, entry := range desktop {
		programs = appendProgram(programs, req, i, entry, app)
	}
	return programs
}

func appendProgram(
	programs []string,
	req models.Request,
	index int,
	entry domain.ExposeEntry,
	app string,
) []string {
	if entry.Process != "" {
		return appendNamed(programs, req, entry, app)
	}
	if index != 0 {
		return programs
	}
	program, err := appExecutable(app)
	if err != nil {
		return programs
	}
	return append(programs, program)
}

func appendNamed(
	programs []string,
	req models.Request,
	entry domain.ExposeEntry,
	app string,
) []string {
	if program, ok := movedProgram(req.Workdir, entry.Process, app); ok {
		return append(programs, program)
	}
	found, reason, err := discover.Declared(req, domain.ExposeEntry{Name: entry.Name, Path: entry.Process})
	if err != nil || reason != "" {
		return programs
	}
	return append(programs, found[0].Target)
}

func movedProgram(
	workdir string,
	process string,
	app string,
) (string, bool) {
	if !strings.EqualFold(filepath.Ext(app), models.BundleExt) || workfs.Inside(workdir, app) {
		return "", false
	}
	rel, err := filepath.Rel(workdir, fsguard.ExpandPath(process, workdir))
	if err != nil {
		return "", false
	}
	_, inside, ok := strings.Cut(rel, models.BundleExt+string(filepath.Separator))
	if !ok {
		return "", false
	}
	program := filepath.Join(app, inside)
	return program, workfs.Inside(app, program)
}
