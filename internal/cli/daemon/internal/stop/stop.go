package stop

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
)

var (
	ErrNobodyHolds = errors.New("daemon: nobody holds the home of the Core that answers")
	ErrHeld        = errors.New("daemon: Core holds its home")
)

type Stopper interface {
	Stop(
		ctx context.Context,
	) error
	ForgetUnlessHeld() error
}

type stopper struct {
	socket   string
	homeLock string
	pidFile  string
	readPID  func() (int, error)
	isLive   func() bool
}

func New(
	socket string,
	homeLock string,
	pidFile string,
	readPID func() (int, error),
	isLive func() bool,
) Stopper {
	return &stopper{socket: socket, homeLock: homeLock, pidFile: pidFile, readPID: readPID, isLive: isLive}
}

func (s *stopper) Stop(
	ctx context.Context,
) error {
	holder, err := s.holder()
	if errors.Is(err, ErrNobodyHolds) && s.isLive() {
		return err
	}
	if err != nil {
		slog.DebugContext(ctx, "daemon: whose Core this is isn't known, it is left alone", "err", err)
		return nil
	}
	if started, err := s.readPID(); err != nil || started != holder {
		return s.forget()
	}

	core, err := client.New(gateway.LocalURI(s.socket))
	if err != nil {
		return fmt.Errorf("daemon: stop: %w", err)
	}
	if _, err := core.Shutdown(ctx); err != nil {
		return fmt.Errorf("daemon: stop: %w", err)
	}
	return s.forget()
}

func (s *stopper) holder() (int, error) {
	lock, err := filelock.TryHold(s.homeLock)
	if err == nil {
		return 0, errors.Join(ErrNobodyHolds, lock.Close())
	}
	if !errors.Is(err, filelock.ErrHeld) {
		return 0, err
	}
	return filelock.Holder(s.homeLock)
}

func (s *stopper) ForgetUnlessHeld() error {
	lock, err := filelock.TryHold(s.homeLock)
	if errors.Is(err, filelock.ErrHeld) {
		return ErrHeld
	}
	if errors.Is(err, fs.ErrNotExist) {
		return s.forget()
	}
	if err != nil {
		return fmt.Errorf("daemon: who runs Core: %w", err)
	}
	return errors.Join(lock.Close(), s.forget())
}

func (s *stopper) forget() error {
	if err := os.Remove(s.pidFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("daemon: remove pid file: %w", err)
	}
	return nil
}
