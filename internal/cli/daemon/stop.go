package daemon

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

func (m *Manager) HasStarted() bool {
	_, err := os.Lstat(m.PIDFile)
	return err == nil
}

func (m *Manager) Stop(
	ctx context.Context,
) error {
	holder, err := filelock.Holder(m.HomeLock)
	if err != nil {
		slog.DebugContext(ctx, "daemon: whose Core this is isn't known, it is left alone", "err", err)
		return nil
	}
	if started, err := m.ReadPID(); err != nil || started != holder {
		return m.forget()
	}

	core, err := client.New(gateway.LocalURI(m.Socket))
	if err != nil {
		return fmt.Errorf("daemon: stop: %w", err)
	}
	if _, err := core.Shutdown(ctx); err != nil {
		return fmt.Errorf("daemon: stop: %w", err)
	}
	return m.forget()
}

func (m *Manager) CheckSilence() error {
	lock, err := filelock.TryHold(m.HomeLock)
	if errors.Is(err, filelock.ErrHeld) {
		return m.notAnswering()
	}
	if errors.Is(err, fs.ErrNotExist) {
		return m.forget()
	}
	if err != nil {
		return fmt.Errorf("daemon: who runs Core: %w", err)
	}
	return errors.Join(lock.Close(), m.forget())
}

func (m *Manager) notAnswering() error {
	holder, err := filelock.Holder(m.HomeLock)
	if err != nil {
		return ErrNotAnswering
	}
	return fmt.Errorf("%w (process %d)", ErrNotAnswering, holder)
}

func (m *Manager) forget() error {
	if err := os.Remove(m.PIDFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("daemon: remove pid file: %w", err)
	}
	return nil
}
