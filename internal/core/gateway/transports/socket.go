package transports

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway/transports/internal/refusal"
)

const claimSuffix = ".lock"

var chmod = os.Chmod

// ErrDaemonRunning is returned when a Quiver daemon already owns the socket path or named pipe.
var ErrDaemonRunning = errors.New("gateway: daemon already running")

type socketTransport struct {
	path string
	dial func(
		network string,
		address string,
	) (net.Conn, error)
	listen func(
		network string,
		address string,
	) (net.Listener, error)
	remove func(
		path string,
	) error
}

func NewSocket(
	path string,
) Transport {
	return &socketTransport{path: path, dial: net.Dial, listen: net.Listen, remove: os.Remove}
}

func (s *socketTransport) Listen() (net.Listener, error) {
	dir := filepath.Dir(s.path)
	if err := fns.MkdirAll(context.Background(), dir, 0o750); err != nil {
		return nil, fmt.Errorf("gateway: socket: mkdir %s: %w", dir, err)
	}

	claim, err := s.claim()
	if err != nil {
		return nil, err
	}

	ln, err := s.bind(claim)
	if err != nil {
		return nil, errors.Join(err, claim.Close())
	}
	return ln, nil
}

func (s *socketTransport) claim() (io.Closer, error) {
	claim, err := filelock.TryHold(s.path + claimSuffix)
	if errors.Is(err, filelock.ErrHeld) {
		return nil, ErrDaemonRunning
	}
	if err != nil {
		return nil, fmt.Errorf("gateway: socket: claim %s: %w", s.path, err)
	}
	return claim, nil
}

func (s *socketTransport) bind(
	claim io.Closer,
) (net.Listener, error) {
	if err := s.handleStale(); err != nil {
		return nil, err
	}

	ln, err := s.listen("unix", s.path)
	if err != nil {
		return nil, fmt.Errorf("gateway: socket: listen %s: %w", s.path, err)
	}
	if unixLn, ok := ln.(*net.UnixListener); ok {
		unixLn.SetUnlinkOnClose(false)
	}

	boundInfo, err := s.protect()
	if err != nil {
		return nil, errors.Join(err, ln.Close(), s.remove(s.path))
	}
	return &socketListener{Listener: ln, path: s.path, boundInfo: boundInfo, claim: claim}, nil
}

func (s *socketTransport) protect() (os.FileInfo, error) {
	if err := s.keepPrivate(); err != nil {
		return nil, fmt.Errorf("gateway: socket: chmod %s: %w", s.path, err)
	}
	boundInfo, err := os.Stat(s.path)
	if err != nil {
		return nil, fmt.Errorf("gateway: socket: stat %s: %w", s.path, err)
	}
	return boundInfo, nil
}

func (s *socketTransport) keepPrivate() error {
	if runtime.GOOS == "windows" {
		return nil
	}
	return chmod(s.path, 0o600)
}

func (s *socketTransport) handleStale() error {
	if _, err := os.Stat(s.path); os.IsNotExist(err) {
		return nil
	}

	conn, err := s.dial("unix", s.path)
	if err == nil {
		return errors.Join(ErrDaemonRunning, conn.Close())
	}
	if refusal.IsRefused(err) {
		return s.remove(s.path)
	}
	if refusal.IsBacklogFull(err) {
		return ErrDaemonRunning
	}
	return fmt.Errorf("gateway: socket: whether somebody listens on %s: %w", s.path, err)
}
