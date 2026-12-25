package yielding

import (
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/fsguard"
)

func (y *Yielding) move(
	from string,
	to string,
) error {
	refused := y.rename(from, to)
	if refused == nil {
		return nil
	}
	info, err := os.Lstat(from)
	if err != nil || !info.Mode().IsRegular() {
		return refused
	}
	content, err := os.ReadFile(filepath.Clean(from))
	if err != nil {
		return err
	}
	if err := fsguard.SwapFile(to, content); err != nil {
		return err
	}
	return os.Remove(from)
}
