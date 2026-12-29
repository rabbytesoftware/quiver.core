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
)

func (e *exposer) Remove(
	ctx context.Context,
	l models.Layout,
	claim models.Claim,
	keep map[string]bool,
) error {
	claimed, err := e.claimedBy(l, claim)
	return errors.Join(err, e.setAside(claimed, keep), e.clearClaimed(ctx, l, claim))
}

func (e *exposer) claimedBy(
	l models.Layout,
	claim models.Claim,
) (claimed []string, err error) {
	return e.claimedAs(l, claim, isBundle)
}

func isBundle(
	name string,
) bool {
	return strings.HasSuffix(name, models.BundleExt)
}

func (e *exposer) claimedAs(
	l models.Layout,
	claim models.Claim,
	isWanted func(
		name string,
	) bool,
) (claimed []string, err error) {
	failures := []error{}
	for _, dir := range l.Apps {
		found, err := e.claimedIn(dir, claim, isWanted)
		claimed = append(claimed, found...)
		failures = append(failures, err)
	}
	return claimed, errors.Join(failures...)
}

func (e *exposer) claimedIn(
	dir string,
	claim models.Claim,
	isWanted func(
		name string,
	) bool,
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
		if !d.IsDir() || !isWanted(d.Name()) || !e.bundles.Owner(path).ClaimedBy(claim) {
			continue
		}
		claimed = append(claimed, path)
	}
	return claimed, nil
}
