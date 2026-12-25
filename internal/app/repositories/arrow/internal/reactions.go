package arrowinternal

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type reactions struct {
	store arrowstore.Store
	vault vault.Vault
	hub   apphub.WebSocketHub
	hooks *hooks

	keepNamed func(ctx context.Context, arrow domain.Arrow) error
}

func RegisterReactions(
	axArrow asynx.Asynx[domain.Arrow],
	store arrowstore.Store,
	v vault.Vault,
	hub apphub.WebSocketHub,
	keepNamed func(ctx context.Context, arrow domain.Arrow) error,
) (Hooks, error) {
	r := &reactions{store: store, vault: v, hub: hub, hooks: &hooks{}, keepNamed: keepNamed}
	topics := []struct {
		topic   string
		project asynxModels.DurableHandler[domain.Arrow]
	}{
		{"arrow.added.*", r.projectAdded},
		{"arrow.advanced.*", r.projectUpdated},
		{"arrow.manifest_refreshed.*", r.projectUpdated},
		{"arrow.installed.*", r.projectInstallStamp},
		{"arrow.uninstalled.*", r.projectInstallStamp},
		{"arrow.available_checked.*", r.projectVersionCheck},
		{"arrow.stars_checked.*", r.projectStars},
		{"arrow.measured.*", r.projectMeasured},
		{"arrow.user_installed.*", r.projectUsage},
		{"arrow.last_used.*", r.projectUsage},
		{"arrow.dropped.*", r.projectUsage},
		{"arrow.needed.*", r.projectUsage},
	}

	for _, t := range topics {
		if err := subscribe(axArrow, t.topic, t.project); err != nil {
			return nil, err
		}
	}

	if _, err := axArrow.OnForget(r.projectForgotten); err != nil {
		return nil, fmt.Errorf("catalog projection: subscribe arrow forget: %w", err)
	}

	return r.hooks, nil
}

func subscribe(
	axArrow asynx.Asynx[domain.Arrow],
	topic string,
	project asynxModels.DurableHandler[domain.Arrow],
) error {
	if err := bind.OnEvent(axArrow, asynx.Topic(topic), project); err != nil {
		return fmt.Errorf("catalog projection: subscribe %s: %w", topic, err)
	}
	return nil
}

func (r *reactions) project(
	ctx context.Context,
	arrow domain.Arrow,
	react func(ctx context.Context, arrow domain.Arrow),
) error {
	if react != nil {
		react(ctx, arrow)
	}

	if err := r.store.Project(ctx, arrow); err != nil {
		slog.ErrorContext(ctx, "catalog projection: write read model",
			"ns", arrow.Namespace, "err", err)
		return fmt.Errorf("catalog projection: write read model %s: %w", arrow.Namespace, err)
	}

	r.broadcast(apphub.ArrowEvent{Kind: apphub.CatalogUpserted, Arrow: arrow})
	return nil
}

func (r *reactions) projectNaming(
	ctx context.Context,
	arrow domain.Arrow,
	react func(ctx context.Context, arrow domain.Arrow),
) error {
	if err := r.project(ctx, arrow, react); err != nil {
		return err
	}
	if err := r.keepNamed(ctx, arrow); err != nil {
		return fmt.Errorf("catalog projection: what %s names: %w", arrow.Namespace, err)
	}
	return nil
}

func (r *reactions) projectAdded(
	ctx context.Context,
	evt asynxModels.Event[domain.Arrow],
) error {
	return r.projectNaming(ctx, evt.Aggregate, r.hooks.runAdded)
}

func (r *reactions) projectUpdated(
	ctx context.Context,
	evt asynxModels.Event[domain.Arrow],
) error {
	return r.projectNaming(ctx, evt.Aggregate, r.hooks.runUpdated)
}

func (r *reactions) projectInstallStamp(
	ctx context.Context,
	evt asynxModels.Event[domain.Arrow],
) error {
	return r.project(ctx, evt.Aggregate, nil)
}

func (r *reactions) projectVersionCheck(
	ctx context.Context,
	evt asynxModels.Event[domain.Arrow],
) error {
	return r.project(ctx, evt.Aggregate, nil)
}

func (r *reactions) projectUsage(
	ctx context.Context,
	evt asynxModels.Event[domain.Arrow],
) error {
	return r.project(ctx, evt.Aggregate, nil)
}

func (r *reactions) projectStars(
	ctx context.Context,
	evt asynxModels.Event[domain.Arrow],
) error {
	return r.project(ctx, evt.Aggregate, nil)
}

func (r *reactions) projectMeasured(
	ctx context.Context,
	evt asynxModels.Event[domain.Arrow],
) error {
	return r.project(ctx, evt.Aggregate, nil)
}

func (r *reactions) projectForgotten(
	ctx context.Context,
	evt asynxModels.Event[domain.Arrow],
) {
	arrow := evt.Aggregate

	if err := r.store.ProjectForget(ctx, arrow); err != nil {
		slog.ErrorContext(ctx, "catalog projection: delete from read model",
			"ns", arrow.Namespace, "err", err)
		return
	}

	r.hooks.runRemoved(ctx, arrow.Namespace)
	r.deleteWorkDir(ctx, arrow.Namespace)

	r.broadcast(apphub.ArrowEvent{Kind: apphub.CatalogRemoved, Arrow: arrow})
}

func (r *reactions) broadcast(
	evt apphub.ArrowEvent,
) {
	if r.hub == nil {
		return
	}
	r.hub.BroadcastArrow(evt)
}

func (r *reactions) deleteWorkDir(
	ctx context.Context,
	ns domain.Namespace,
) {
	if r.vault == nil {
		return
	}
	if err := r.vault.DeleteWorkDir(ctx, ns); err != nil {
		slog.WarnContext(ctx, "catalog: vault forget: delete work dir failed",
			"ns", ns, "err", err)
	}
}
