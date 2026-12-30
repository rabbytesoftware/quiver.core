package bundle

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func (e *exposer) Remove(
	_ context.Context,
	l models.Layout,
	claim models.Claim,
	keep map[string]bool,
) error {
	var errs []error
	for _, dir := range l.Apps {
		errs = append(errs, e.removeAppsIn(dir, claim, keep))
	}
	return errors.Join(errs...)
}

func (e *exposer) removeAppsIn(
	dir string,
	claim models.Claim,
	keep map[string]bool,
) error {
	claimed, err := e.bundles.Claimed(dir, claim)
	if err != nil {
		return err
	}

	var errs []error
	for _, path := range claimed {
		if keep[path] {
			continue
		}
		errs = append(errs, removeAll(path), removeAll(path+workfs.AsideSuffix))
	}
	return errors.Join(errs...)
}

func removeAll(
	path string,
) error {
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}
