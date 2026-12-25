package bundle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/ownership"
)

func (e *exposer) Remove(
	_ context.Context,
	l models.Layout,
	claim models.Claim,
	keep map[string]bool,
) error {
	claimed, err := e.Claimed(l, claim)
	return errors.Join(err, ownership.RemoveClaimed(claimed, keep))
}

func (e *exposer) Places(
	l models.Layout,
) []string {
	return l.Apps
}

func (e *exposer) Claimed(
	l models.Layout,
	claim models.Claim,
) (claimed []string, err error) {
	failures := []error{}
	for _, dir := range l.Apps {
		found, err := e.claimedIn(dir, claim)
		claimed = append(claimed, found...)
		failures = append(failures, err)
	}
	return claimed, errors.Join(failures...)
}

func (e *exposer) claimedIn(
	dir string,
	claim models.Claim,
) (claimed []string, err error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	for _, d := range entries {
		path := filepath.Join(dir, d.Name())
		if !d.IsDir() || !strings.HasSuffix(d.Name(), models.BundleExt) || !e.bundles.Owner(path).ClaimedBy(claim) {
			continue
		}
		claimed = append(claimed, path)
	}
	return claimed, nil
}
