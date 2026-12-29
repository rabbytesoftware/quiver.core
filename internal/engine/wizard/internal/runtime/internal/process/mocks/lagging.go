package mocks

import (
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

type Lagging struct {
	proclist.Proclist
	Shown domainRuntime.ProcessID
}

func (l Lagging) Family(
	process domainRuntime.Process,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	family, err := l.Proclist.Family(process, known)
	if slices.Contains(family, l.Shown) {
		return family, err
	}
	return append([]domainRuntime.ProcessID{l.Shown}, family...), err
}

func (l Lagging) IsRunning(
	process domainRuntime.ProcessID,
) bool {
	return process == l.Shown || l.Proclist.IsRunning(process)
}
