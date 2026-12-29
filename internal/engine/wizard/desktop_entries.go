package wizard

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func desktopOf(
	steps []domainstep.Step,
) []domain.ExposeEntry {
	var entries []domain.ExposeEntry
	for _, s := range steps {
		expose, isExpose := s.(domainstep.ExposeStep)
		if !isExpose || expose.Kind != string(domain.ExposeKindDesktop) {
			continue
		}
		entries = append(entries, domain.ExposeEntry{Name: expose.Name, Path: expose.Path})
	}
	return entries
}
