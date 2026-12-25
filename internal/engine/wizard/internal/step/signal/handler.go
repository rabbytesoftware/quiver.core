package signal

import (
	"context"
	"errors"
	"fmt"
	"time"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

const unsaid = 0

var ErrNoProcess = errors.New("signal: no process for namespace")

type handler struct{}

func NewHandler() wizstep.Handler[domainstep.SignalStep] {
	return handler{}
}

func (handler) Execute(
	ctx context.Context,
	req wizstep.Request,
	s domainstep.SignalStep,
) error {
	patience, err := patienceOf(s.Timeout.Resolve(req.OSArch.String()))
	if err != nil {
		return err
	}
	if req.Target == nil {
		return ErrNoProcess
	}
	return req.Target.Signal(ctx, s.Signal.Resolve(req.OSArch.String()), patience)
}

func patienceOf(
	timeout string,
) (time.Duration, error) {
	if timeout == "" {
		return unsaid, nil
	}
	patience, err := time.ParseDuration(timeout)
	if err != nil {
		return unsaid, fmt.Errorf("invalid timeout %q: %w", timeout, err)
	}
	return patience, nil
}
