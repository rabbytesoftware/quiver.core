package filelock

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
)

const interval = 50 * time.Millisecond

var ErrHeld = errors.New("filelock: held by someone else")

func Hold(
	ctx context.Context,
	path string,
) (io.Closer, error) {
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
	if err := try(file); err != nil {
		return nil, errors.Join(fmt.Errorf("filelock: %s: %w", path, err), file.Close())
	}
	return file, nil
}
