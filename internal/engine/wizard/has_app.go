package wizard

import (
	"context"
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
)

func (w *wizard) HasApp(
	ctx context.Context,
	workdir string,
) (bool, error) {
	_, err := w.shelf.AppEntry(ctx, workdir)
	if errors.Is(err, shelf.ErrNoApp) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("has app %s: %w", workdir, err)
	}
	return true, nil
}
