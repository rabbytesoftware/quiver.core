package transcript

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/archive"
)

type Key struct {
	Owner  domain.Namespace
	Method string
	Run    string
}

func (k Key) slot() archive.Slot {
	return archive.NewSlot(k.Owner.String(), k.Method)
}
