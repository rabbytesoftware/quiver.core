package recording

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/note"
)

type label struct {
	Dropped bool `json:"dropped"`
}

func hasDropped(
	root *os.Root,
	name string,
) bool {
	read, err := note.Read[label](root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		slog.Warn("recording: whether text was dropped is not known", "err", err)
		return true
	}
	return read.Dropped
}
