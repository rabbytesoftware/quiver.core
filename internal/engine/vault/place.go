package vault

import (
	"context"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
)

type place struct {
	rel      string
	path     string
	inside   nested.Inside
	nested   bool
	spare    bool
	recorded bool
	removing bool
}

func (p place) footprint(
	ctx context.Context,
) (bytes int64, files int, err error) {
	bytes, files, err = fns.Footprint(ctx, p.path)
	if err != nil {
		return 0, 0, err
	}
	for _, folder := range p.inside.Outermost() {
		othersBytes, othersFiles, err := fns.Footprint(ctx, filepath.Join(p.path, filepath.FromSlash(folder)))
		if err != nil {
			return 0, 0, err
		}
		bytes = max(bytes-othersBytes, 0)
		files = max(files-othersFiles, 0)
	}
	return bytes, files, nil
}
