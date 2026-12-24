package internal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/starting"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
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
) (io.Closer, error) {
	store, err := storeOf(cfg.homeDir)
	if err != nil {
		return nil, fmt.Errorf("internal: home: %w", err)
	}
	lock := filepath.Join(store, paths.HomeLock)
	home, err := filelock.TryHold(lock)
	if errors.Is(err, filelock.ErrHeld) {
		home, err = awaitHome(ctx, lock, cfg)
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
	cfg internalOpts,
) (io.Closer, error) {
	slog.InfoContext(ctx, "internal: waiting for another Core to leave the folder", "folder", filepath.Dir(lock))
	defer giveNotice(ctx, cfg)()
	ctx, cancel := context.WithTimeout(ctx, homePatience)
	defer cancel()
	return filelock.Hold(ctx, lock)
}

func giveNotice(
	ctx context.Context,
	cfg internalOpts,
) func() {
	if cfg.listener == nil {
		return func() {}
	}
	notice := noticeOn(cfg)
	return func() { endNotice(context.WithoutCancel(ctx), notice) }
}

func endNotice(
	ctx context.Context,
	notice *starting.Notice,
) {
	ctx, cancel := context.WithTimeout(ctx, apiDrainTimeout)
	defer cancel()
	if err := notice.End(ctx); err != nil {
		slog.WarnContext(ctx, "internal: end the notice of a start", "err", err)
	}
}

func noticeOn(
	cfg internalOpts,
) *starting.Notice {
	lent := cfg.listener.Lend()
	if cfg.scheme == "tcp" {
		return starting.Give(lent, homeIsHeld)
	}
	return starting.GiveLocal(lent, homeIsHeld, usecases.NewSystemUsecase(cfg.stop))
}

func storeOf(
	homeDir string,
) (string, error) {
	if homeDir == "" {
		return paths.Store()
	}
	return paths.StoreAt(homeDir)
}
