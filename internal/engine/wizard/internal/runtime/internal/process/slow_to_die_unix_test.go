//go:build darwin || linux

package process

import (
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type slowToDie struct {
	program.Program
	started domainRuntime.ProcessID
}

func openSlowToDie(
	process domainRuntime.Process,
) program.Program {
	return slowToDie{Program: neverOutOfPatience(process), started: process.ProcessID}
}

func (s slowToDie) Without(
	isApart func(
		entry proclist.Entry,
	) bool,
) program.Program {
	return dying{Program: s.Program.Without(isApart), started: s.started}
}
