package bundle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/ownership"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func (e *exposer) Former(
	l models.Layout,
	workdir string,
) (former []string) {
	for _, dir := range l.Apps {
		former = append(former, asidesIn(dir)...)
	}
	return slices.DeleteFunc(former, func(
		aside string,
	) bool {
		return e.bundles.Owner(aside).Target != workdir
	})
}

func asidesIn(
	dir string,
) (asides []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if !ownership.IsBundleAside(entry.Name()) {
			continue
		}
		asides = append(asides, filepath.Join(dir, entry.Name()))
	}
	return asides
}

func (e *exposer) setAside(
	bundles []string,
	keep map[string]bool,
) error {
	failures := []error{}
	for _, bundle := range bundles {
		if keep[bundle] {
			continue
		}
		failures = append(failures, e.moveAside(bundle))
	}
	return errors.Join(failures...)
}

func (e *exposer) moveAside(
	bundle string,
) error {
	if err := e.host.Rename(bundle, workfs.FreeAside(workfs.Aside(bundle))); err != nil {
		return fmt.Errorf("remove %s: %w", bundle, err)
	}
	return nil
}

func (e *exposer) clearClaimed(
	ctx context.Context,
	l models.Layout,
	claim models.Claim,
) error {
	asides, err := e.claimedAs(l, claim, ownership.IsBundleAside)
	return errors.Join(err, workfs.Clear(ctx, asides, e.host.IsUsed))
}
