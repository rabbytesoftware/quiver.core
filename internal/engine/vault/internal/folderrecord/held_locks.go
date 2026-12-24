package folderrecord

import (
	"io"
	"log/slog"
)

type heldLocks []io.Closer

func (h heldLocks) release() {
	for _, lock := range h {
		if err := lock.Close(); err != nil {
			slog.Warn("folder record: let go of a lock", "err", err)
		}
	}
}
