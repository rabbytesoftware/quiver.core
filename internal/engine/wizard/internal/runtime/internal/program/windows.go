//go:build windows

package program

import (
	"fmt"
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func groupOf(
	process domainRuntime.Process,
) int {
	return process.Group
}

func (p *program) note() {
	var family []domainRuntime.ProcessID
	for _, process := range p.noted {
		tree, err := p.list.Family(domainRuntime.Process{ProcessID: process})
		if err != nil {
			return
		}
		family = appendNew(family, tree)
	}
	if len(family) == 0 {
		return
	}
	p.noted = family
}

func appendNew(
	family []domainRuntime.ProcessID,
	found []domainRuntime.ProcessID,
) []domainRuntime.ProcessID {
	for _, process := range found {
		if slices.Contains(family, process) {
			continue
		}
		family = append(family, process)
	}
	return family
}

func (p *program) send(
	kind domainstep.SignalKind,
) error {
	switch kind {
	case domainstep.SignalKindGraceful, domainstep.SignalKindKill, domainstep.SignalKindInterrupt:
		t := newTree(p.list)
		defer t.release()
		return t.end(p.noted)
	default:
		return fmt.Errorf("%w: %s", ErrInvalidSignal, kind)
	}
}
