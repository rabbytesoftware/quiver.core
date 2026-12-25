package archive

import (
	"fmt"
	"log/slog"
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

type held struct {
	Run
	readers   int
	reported  bool
	isUnnamed bool
	isFailing bool
}

func load(
	folder string,
	run string,
	half int64,
) (*held, error) {
	rec, err := recording.Load(folder, run, half)
	if err != nil {
		return nil, fmt.Errorf("archive: run %s: %w", run, err)
	}
	return &held{Run: Run{Recording: rec, ID: run}}, nil
}

func (h *held) isWritten(
	isRunning func(
		process domainRuntime.ProcessID,
	) bool,
) bool {
	return slices.ContainsFunc(h.Writers(), isRunning)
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

func (h *held) unsaid(
	last outcome,
) error {
	isRepeated := h.isFailing
	if last.err == nil {
		h.isFailing = isRepeated && !last.hasWorked
		return nil
	}
	h.isFailing = true
	if isRepeated {
		return nil
	}
	return last.err
}
