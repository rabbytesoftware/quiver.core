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

func Stop(
	ctx context.Context,
	socket string,
	homeLock string,
	pidFile string,
	readPID func() (int, error),
	isLive func() bool,
) error {
	holder, err := holderOf(homeLock)
	if errors.Is(err, ErrNobodyHolds) && isLive() {
		return err
	}
	if err != nil {
		slog.DebugContext(ctx, "daemon: whose Core this is isn't known, it is left alone", "err", err)
		return nil
	}
	if started, err := readPID(); err != nil || started != holder {
		return forget(pidFile)
	}

	core, err := client.New(gateway.LocalURI(socket))
	if err != nil {
		return fmt.Errorf("daemon: stop: %w", err)
	}
	if _, err := core.Shutdown(ctx); err != nil {
		return fmt.Errorf("daemon: stop: %w", err)
	}
	return forget(pidFile)
}

func holderOf(
	homeLock string,
) (int, error) {
	lock, err := filelock.TryHold(homeLock)
	if err == nil {
		return 0, errors.Join(ErrNobodyHolds, lock.Close())
	}
	if !errors.Is(err, filelock.ErrHeld) {
		return 0, err
	}
	return filelock.Holder(homeLock)
}

func ForgetUnlessHeld(
	homeLock string,
	pidFile string,
) error {
	lock, err := filelock.TryHold(homeLock)
	if errors.Is(err, filelock.ErrHeld) {
		return ErrHeld
	}
	if errors.Is(err, fs.ErrNotExist) {
		return forget(pidFile)
	}
	if err != nil {
		return fmt.Errorf("daemon: who runs Core: %w", err)
	}
	return errors.Join(lock.Close(), forget(pidFile))
}

func forget(
	pidFile string,
) error {
	if err := os.Remove(pidFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("daemon: remove pid file: %w", err)
	}
	return nil
}
