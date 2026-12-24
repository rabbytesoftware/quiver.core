package archive

import "log/slog"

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
