package repositories

import (
	"context"
	"fmt"

	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (c *Container) RegisterHubProjections(
	hub apphub.WebSocketHub,
) error {
	broadcastRuntime := func(
		_ context.Context,
		rt domainRuntime.ArrowRuntime,
	) {
		hub.BroadcastArrowRuntime(rt)
	}

	if err := c.Runtime.OnRuntimeBegun(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeBegun: %w", err)
	}

	if err := c.Runtime.OnRuntimeEndedDurable(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeEnded: %w", err)
	}

	if err := c.Runtime.OnRuntimeRecovered(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeRecovered: %w", err)
	}

	if err := c.Runtime.OnRuntimeDetached(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeDetached: %w", err)
	}

	if err := c.Runtime.OnRuntimeSurfaceSet(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeSurfaceSet: %w", err)
	}

	if err := c.Runtime.OnRuntimePIDRecorded(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimePIDRecorded: %w", err)
	}

	if err := c.Runtime.OnRuntimeOutdated(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeOutdated: %w", err)
	}

	if err := c.Runtime.OnRuntimeOutdatedCleared(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeOutdatedCleared: %w", err)
	}

	if err := c.Runtime.OnRuntimeStepAdvanced(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeStepAdvanced: %w", err)
	}

	if err := c.Runtime.OnSideChanged(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnSideChanged: %w", err)
	}

	if err := c.Runtime.OnRuntimePreinstalled(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimePreinstalled: %w", err)
	}

	if err := c.Runtime.OnRuntimeInherited(broadcastRuntime); err != nil {
		return fmt.Errorf("repositories: hub OnRuntimeInherited: %w", err)
	}

	if err := c.Collection.OnCollectionFollowed(func(
		_ context.Context,
		q domain.Collection,
	) {
		hub.BroadcastCollection(apphub.CollectionEvent{Kind: apphub.CatalogUpserted, Collection: q})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnCollectionFollowed: %w", err)
	}

	if err := c.Collection.OnCollectionUnfollowed(func(
		_ context.Context,
		ns domain.Namespace,
	) {
		hub.BroadcastCollection(apphub.CollectionEvent{Kind: apphub.CatalogRemoved, Collection: domain.Collection{Namespace: ns}})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnCollectionUnfollowed: %w", err)
	}

	return c.registerDownloads(hub)
}

func (c *Container) registerDownloads(
	hub apphub.WebSocketHub,
) error {
	if err := c.Downloads.OnChanged(func(_ context.Context, queue downloadjob.Queue) {
		hub.BroadcastDownloads(apphub.DownloadEvent{Queue: queue})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnChanged: %w", err)
	}

	if err := c.Downloads.OnProgress(func(_ context.Context, id string, progress downloadjob.Progress) {
		hub.BroadcastDownloads(apphub.DownloadEvent{JobID: id, Progress: &progress})
	}); err != nil {
		return fmt.Errorf("repositories: hub OnProgress: %w", err)
	}
	return nil
}
