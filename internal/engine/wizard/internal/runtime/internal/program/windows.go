//go:build windows

package program

import (
	"context"
	"fmt"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const settledAfter = 1

func groupOf(
	process domainRuntime.Process,
) int {
	return process.Group
}

func (p *program) send(
	ctx context.Context,
	kind domainstep.SignalKind,
) error {
	switch kind {
	case domainstep.SignalKindGraceful, domainstep.SignalKindKill, domainstep.SignalKindInterrupt:
		t := newTree(p.list, p.runningBelow)
		defer t.release()
		return t.end(ctx, p.noted)
	default:
		return fmt.Errorf("%w: %s", ErrInvalidSignal, kind)
	}
}

func (p *program) runningBelow(
	known []domainRuntime.ProcessID,
) []domainRuntime.ProcessID {
	p.lookFrom(known)
	return p.noted
}
