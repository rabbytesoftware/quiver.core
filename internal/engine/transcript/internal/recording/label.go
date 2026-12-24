package recording

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/note"
)

type label struct {
	Dropped  bool                      `json:"dropped"`
	Repeated int64                     `json:"repeated,omitempty"`
	Run      string                    `json:"run,omitempty"`
	Writers  []domainRuntime.ProcessID `json:"writers,omitempty"`
}

func labelOf(
	root *os.Root,
	name string,
) label {
	read, err := note.Read[label](root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return label{}
	}
	if err != nil {
		slog.Warn("recording: whether text was dropped is not known", "err", err)
		return label{Dropped: true}
	}
	return read
}
