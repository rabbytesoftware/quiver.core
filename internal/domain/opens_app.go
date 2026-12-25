package domain

import (
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func OpensApp(
	s step.Step,
	host OS,
) bool {
	run, ok := s.(step.RunStep)
	if !ok || slices.Contains(run.AsWritten, VarArrowApp) {
		return false
	}
	return strings.Contains(run.Command.Resolve(host.String()), "${"+VarArrowApp+"}")
}
