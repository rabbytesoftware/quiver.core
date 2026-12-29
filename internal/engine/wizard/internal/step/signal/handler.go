package signal

import (
	"context"
	"errors"
	"fmt"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

var (
	ErrNoProcess     = errors.New("signal: no process for namespace")
	ErrInvalidSignal = errors.New("signal: invalid signal kind")
)

type handler struct{}

func NewHandler() wizstep.Handler[domainstep.SignalStep] {
	return &handler{}
}

func (h *handler) Execute(
	ctx context.Context,
	req wizstep.Request,
	s domainstep.SignalStep,
) error {
	if req.Program == nil {
		return ErrNoProcess
	}
	sig := s.Signal.Resolve(req.OSArch.String())

	stepCtx := ctx
	var cancel context.CancelFunc
	if ts := s.Timeout.Resolve(req.OSArch.String()); ts != "" {
		d, err := time.ParseDuration(ts)
		if err != nil {
			return fmt.Errorf("invalid timeout %q: %w", ts, err)
		}
		req.Program.StopWithin(d)
		stepCtx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}

	if err := req.Program.Signal(stepCtx, sig); err != nil {
		if errors.Is(err, runtime.ErrInvalidSignal) {
			return ErrInvalidSignal
		}
		return err
	}
	return nil
}
