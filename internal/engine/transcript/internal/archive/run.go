package archive

import (
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

type Run struct {
	recording.Recording
	ID string
}

type held struct {
	Run
	readers  int
	reported bool
}

func (h *held) report(
	err error,
) {
	if h.reported {
		return
	}
	h.reported = true
	slog.Warn("archive: a run that is over can't be removed yet", "run", h.ID, "err", err)
}
