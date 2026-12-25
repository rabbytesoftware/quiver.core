package archive

import (
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/filename"
)

type Slot struct {
	owner  string
	method string
}

func NewSlot(
	owner string,
	method string,
) Slot {
	return Slot{owner: filename.Filename(owner), method: filename.Filename(method)}
}

func (s Slot) folder() string {
	return filepath.Join(s.owner, s.method)
}

func (s Slot) of(
	owner string,
) Slot {
	return Slot{owner: owner, method: s.method}
}
