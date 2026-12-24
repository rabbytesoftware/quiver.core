package retarget

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (w *world) KeepTarget(
	ns domain.Namespace,
	target manifest.Fetched,
) error {
	w.kept[ns] = target
	return w.failing["keep"]
}

func (w *world) Target(
	ns domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	kept, isKept := w.kept[ns]
	if !isKept || kept.Release != release {
		return nil
	}
	return &kept
}
