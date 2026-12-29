package filelock

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock/internal/flock"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
)

const interval = 50 * time.Millisecond

var ErrHeld = errors.New("filelock: held by someone else")

func Hold(
	ctx context.Context,
	path string,
	patience time.Duration,
) (io.Closer, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	held, err := TryHold(path)
	for errors.Is(err, ErrHeld) && tick.Pause(ctx, interval) {
		held, err = TryHold(path)
	}
	return held, err
}

func TryHold(
	path string,
) (io.Closer, error) {
	file, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("filelock: %w", err)
	}
	if err := take(file); err != nil {
		return nil, errors.Join(fmt.Errorf("filelock: %s: %w", path, err), file.Close())
	}
	sign(file)
	return file, nil
}

func take(
	file *os.File,
) error {
	taken, err := flock.Try(file)
	if err != nil {
		return err
	}
	if !taken {
		return ErrHeld
	}
	return nil
}

func Holder(
	path string,
) (int, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return 0, fmt.Errorf("filelock: %w", err)
	}
	holder, err := strconv.Atoi(string(raw))
	if err != nil {
		return 0, fmt.Errorf("filelock: %s: %w", path, err)
	}
	return holder, nil
}

func sign(
	file *os.File,
) {
	err := file.Truncate(0)
	if err == nil {
		_, err = file.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
	}
	if err != nil {
		slog.Warn("filelock: write who holds the lock", "path", file.Name(), "err", err)
	}
}
