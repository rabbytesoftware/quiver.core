package stopping

import (
	"context"
	"errors"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type stranger struct {
	program runtime.Program
	unread  error
}

func strangerWith(
	programs runtime.Runtime,
	pid int,
) stranger {
	found, err := programs.Identify(pid)
	program := programs.Program(domainRuntime.Process{Family: domainRuntime.Family{ProcessID: found}})
	if errors.Is(err, runtime.ErrNobody) {
		return stranger{program: program}
	}
	return stranger{program: program, unread: err}
}

func (s stranger) isThere() bool {
	s.program.Look()
	return s.unread != nil || s.program.Left() != nil
}

func (s stranger) await(
	ctx context.Context,
	patience time.Duration,
) error {
	return errors.Join(s.unread, s.program.AwaitEnd(ctx, patience))
}

func (s stranger) Signal(
	context.Context,
	domainstep.SignalKind,
	time.Duration,
) error {
	if s.isThere() {
		return ErrNotRecognised
	}
	return nil
}
