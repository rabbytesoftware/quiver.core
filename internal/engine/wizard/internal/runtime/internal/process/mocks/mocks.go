package mocks

import (
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

type SlowToDie struct {
	program.Program
	Process domainRuntime.ProcessID
}

func (s SlowToDie) Without(
	isApart func(
		entry proclist.Entry,
	) bool,
) program.Program {
	return Dying{Program: s.Program.Without(isApart), Process: s.Process}
}
