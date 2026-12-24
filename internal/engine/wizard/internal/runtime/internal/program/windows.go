//go:build windows

package program

import (
	"fmt"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func groupOf(
	process domainRuntime.Process,
) int {
	return process.Group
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
