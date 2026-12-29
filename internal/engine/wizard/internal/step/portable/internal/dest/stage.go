package dest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/unpack"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

const stagingSuffix = ".quiver-tmp"

func stageOwned(
	ctx context.Context,
	to string,
	source string,
	unit unpack.Unit,
	build Build,
	isUsed workfs.InUse,
) (unpack.Result, error) {
	staging := sibling(to, stagingSuffix)
	if err := clearLeftovers(ctx, staging, to, isUsed); err != nil {
		return unpack.Result{}, err
	}

	result, err := build(filepath.Join(staging, unit.Dir))
	if err == nil {
		err = markOwned(staging, source)
	}
	if err == nil {
		err = replace(ctx, staging, to, isUsed)
	}
	if err != nil {
		_ = os.RemoveAll(staging)
		return unpack.Result{}, fmt.Errorf("portable: %w", err)
	}

	return relocate(result, staging, to), nil
}

func stageUnit(
	ctx context.Context,
	to string,
	unit unpack.Unit,
	build Build,
	isUsed workfs.InUse,
) (unpack.Result, error) {
	final, staging, err := unitPaths(to, unit.Dir)
	if err != nil {
		return unpack.Result{}, err
	}

	if err := clearLeftovers(ctx, staging, final, isUsed); err != nil {
		return unpack.Result{}, err
	}

	result, err := build(staging)
	if err == nil {
		err = requireUnit(final, unit.Proof)
	}
	if err == nil {
		err = replace(ctx, staging, final, isUsed)
	}
	if err != nil {
		_ = os.RemoveAll(staging)
		return unpack.Result{}, fmt.Errorf("portable: %w", err)
	}

	return relocate(result, staging, final), nil
}

func clearLeftovers(
	ctx context.Context,
	staging string,
	place string,
	isUsed workfs.InUse,
) error {
	if err := os.RemoveAll(staging); err != nil {
		return fmt.Errorf("portable: remove leftover %s: %w", staging, workfs.Explained(err))
	}
	if err := workfs.Retire(ctx, workfs.HiddenAside(place), isUsed, os.Rename); err != nil {
		return fmt.Errorf("portable: leftovers: %w", err)
	}
	return nil
}

func replace(
	ctx context.Context,
	staging string,
	place string,
	isUsed workfs.InUse,
) error {
	aside := workfs.HiddenAside(place)
	if err := workfs.Swap(staging, place, aside, os.Rename); err != nil {
		return err
	}
	if err := workfs.Retire(ctx, aside, isUsed, os.Rename); err != nil {
		slog.WarnContext(ctx, "portable: the files of the previous version are left behind", "path", place, "err", err)
	}
	return nil
}

func unitPaths(
	to string,
	name string,
) (string, string, error) {
	parent := filepath.Clean(to)
	final := filepath.Join(to, name)
	staging := sibling(final, stagingSuffix)
	if name == "." || name == ".." || filepath.Dir(final) != parent || filepath.Dir(staging) != parent {
		return "", "", fmt.Errorf("portable: %q is not a direct child of %s", name, to)
	}

	return final, staging, nil
}

func requireUnit(
	final string,
	proof string,
) error {
	_, err := os.Lstat(final)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat %s: %w", final, err)
	}
	if _, err := os.Lstat(filepath.Join(final, proof)); err != nil {
		return fmt.Errorf("%w: %s has no %s", ErrUnowned, final, proof)
	}
	return nil
}

func relocate(
	result unpack.Result,
	from string,
	to string,
) unpack.Result {
	apps := make([]unpack.App, 0, len(result.Apps))
	for _, app := range result.Apps {
		apps = append(apps, unpack.App{
			Name:  app.Name,
			Entry: workfs.Relocate(app.Entry, from, to),
			Icon:  workfs.Relocate(app.Icon, from, to),
		})
	}

	return unpack.Result{Apps: apps, Output: workfs.Relocate(result.Output, from, to)}
}

func sibling(
	path string,
	suffix string,
) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+suffix)
}
