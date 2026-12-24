package domain

import (
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func OpensApp(
	s step.Step,
	host OS,
) bool {
	run, ok := s.(step.RunStep)
	return ok && strings.Contains(run.Command.Resolve(host.String()), "${"+VarArrowApp+"}")
}
