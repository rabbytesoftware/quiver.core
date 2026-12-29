package wait

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
)

const (
	interval   = 100 * time.Millisecond
	askTimeout = 250 * time.Millisecond
)

var (
	ErrSilent   = errors.New("daemon: Core never answered")
	ErrStarting = errors.New("daemon: Core said that it is starting")
)

func UntilReady(
	ctx context.Context,
	socket string,
	patience time.Duration,
) error {
	deadline := time.Now().Add(patience)
	late := ErrSilent
	for {
		err := notReady(ctx, socket)
		if err == nil {
			return nil
		}
		late = whyLate(late, err)
		if time.Now().After(deadline) {
			return late
		}
		if !tick.Pause(ctx, interval) {
			return fmt.Errorf("daemon: waiting for socket: %w", ctx.Err())
		}
	}
}

func whyLate(
	before error,
	err error,
) error {
	if client.IsStarting(err) {
		return ErrStarting
	}
	return before
}

func notReady(
	ctx context.Context,
	socket string,
) error {
	core, err := client.New(gateway.LocalURI(socket))
	if err != nil {
		return err
	}
	asking, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	err = core.Health(asking)
	if _, isSilent := errors.AsType[*client.ConnError](err); isSilent || client.IsStarting(err) {
		return err
	}
	return asking.Err()
}
