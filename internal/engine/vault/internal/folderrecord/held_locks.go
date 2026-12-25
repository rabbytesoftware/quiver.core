package folderrecord

import (
	"errors"
	"io"
	"log/slog"
)

type heldLocks []io.Closer

func (h heldLocks) release() {
	failures := make([]error, len(h))
	for i, lock := range h {
		failures[i] = lock.Close()
	}
	if err := errors.Join(failures...); err != nil {
		slog.Warn("folder record: let go of the locks", "err", err)
	}
}
