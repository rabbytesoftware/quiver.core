package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
)

var errNobodyHolds = errors.New("daemon: nobody holds the home of the Core that answers")

func (m *Manager) HasStarted() bool {
	_, err := os.Lstat(m.PIDFile)
	return err == nil && filepath.Dir(m.PIDFile) == filepath.Clean(m.Home)
}

func (m *Manager) Stop(
	ctx context.Context,
) error {
	if !m.HasStarted() {
		return nil
	}
	holder, err := m.holder()
	if errors.Is(err, errNobodyHolds) && m.IsLive() {
		return m.earlier()
	}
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

func (m *Manager) earlier() error {
	started, err := m.ReadPID()
	if err != nil {
		return ErrEarlierCore
	}
	return fmt.Errorf("%w; if process %d is Core, end it, and the next command starts this version", ErrEarlierCore, started)
}

func (m *Manager) holder() (int, error) {
	lock, err := filelock.TryHold(m.HomeLock)
	if err == nil {
		return 0, errors.Join(errNobodyHolds, lock.Close())
	}
	if !errors.Is(err, filelock.ErrHeld) {
		return 0, err
	}
	return filelock.Holder(m.HomeLock)
}

func (m *Manager) ForgetUnlessHeld() error {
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
