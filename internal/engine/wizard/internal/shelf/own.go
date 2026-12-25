package shelf

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/discover"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func (s *shelf) Own(
	ctx context.Context,
	workdir string,
) []string {
	own := []string{workfs.Resolved(workdir)}
	app, err := s.AppEntry(ctx, workdir)
	if err != nil {
		return own
	}
	return append(own, workfs.Resolved(app))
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
