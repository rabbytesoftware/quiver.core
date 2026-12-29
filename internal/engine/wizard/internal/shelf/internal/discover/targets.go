package discover

import (
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

func Targets(
	layout models.Layout,
	workdir string,
	entries []domain.ExposeEntry,
) []string {
	req := models.Request{Layout: layout, Workdir: filepath.Clean(workdir)}
	targets := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Path == domain.ExposeAuto {
			continue
		}
		found, reason, err := Declared(req, entry)
		if err != nil || reason != "" {
			continue
		}
		targets = append(targets, found[0].Target)
	}
	return targets
}
