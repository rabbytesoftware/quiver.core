package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/adapter"
	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func newDownloads(
	adapters *adapter.Container,
	homeDir string,
) (ax bind.Bound[downloadjob.Queue], root string, err error) {
	root, err = resolveDownloadsPath(homeDir)
	if err != nil {
		return nil, "", fmt.Errorf("downloads path: %w", err)
	}
	ax, err = openDownloads(adapters)
	if err != nil {
		return nil, "", fmt.Errorf("asynx download: %w", err)
	}
	return ax, root, nil
}

func openDownloads(
	adapters *adapter.Container,
) (bind.Bound[downloadjob.Queue], error) {
	ax, err := newAsynx[downloadjob.Queue](adapters.Download)
	if err != nil {
		return nil, err
	}
	_, err = downloadqueue.Stored(context.Background(), ax)
	if err == nil {
		return ax, nil
	}
	leave(ax)
	if errors.Is(err, sqlite.ErrRead) {
		return nil, err
	}
	if err := adapters.RenewDownload(err); err != nil {
		return nil, err
	}
	return newAsynx[downloadjob.Queue](adapters.Download)
}

func leave(
	ax bind.Bound[downloadjob.Queue],
) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdown.DiscardTimeout)
	defer cancel()

	ax.Ready()
	if err := ax.Shutdown(ctx); err != nil {
		slog.Warn("app container: leave the unreadable download queue", "err", err)
	}
}

func resolveDownloadsPath(
	homeDir string,
) (string, error) {
	if homeDir != "" {
		return paths.DownloadsAt(homeDir)
	}
	return paths.Downloads()
}
