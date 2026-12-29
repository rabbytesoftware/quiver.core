package shelf

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/discover"
)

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
