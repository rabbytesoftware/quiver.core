package internal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

const (
	homeIsHeld   = "another Core still uses this folder"
	homePatience = apiDrainTimeout + updateCommitsDrainTimeout + appDrainTimeout +
		engineDrainTimeout + adapterCloseTimeout + homeReleaseTimeout
)

func holdHome(
	ctx context.Context,
	cfg internalOpts,
	notice *notice,
) (io.Closer, error) {
	store, err := storeOf(cfg.homeDir)
	if err != nil {
		return nil, fmt.Errorf("internal: home: %w", err)
	}
	lock := filepath.Join(store, paths.HomeLock)
	home, err := filelock.TryHold(lock)
	if errors.Is(err, filelock.ErrHeld) {
		home, err = awaitHome(ctx, lock, notice)
	}
	if errors.Is(err, filelock.ErrHeld) {
		return nil, fmt.Errorf("%w: %s", ErrHomeInUse, filepath.Dir(store))
	}
	if err != nil {
		return nil, fmt.Errorf("internal: home: %w", err)
	}
	return home, nil
}

func awaitHome(
	ctx context.Context,
	lock string,
	notice *notice,
) (io.Closer, error) {
	slog.InfoContext(ctx, "internal: waiting for another Core to leave the folder", "folder", filepath.Dir(lock))
	notice.say(homeIsHeld)
	defer notice.say(isPreparing)
	ctx, cancel := context.WithTimeout(ctx, homePatience)
	defer cancel()
	return filelock.Hold(ctx, lock)
}

func storeOf(
	homeDir string,
) (string, error) {
	if homeDir == "" {
		return paths.Store()
	}
	return paths.StoreAt(homeDir)
}
