package selfarrow

import (
	"context"
	"errors"
	"fmt"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Follower interface {
	IsOwn(
		ns domain.Namespace,
	) bool
	Follow(
		ctx context.Context,
		channel string,
	) (goBack func(
		ctx context.Context,
	) error, err error)
}

type follower struct {
	arrows   arrowCatalog
	runtime  runtimeMarker
	settings Settings
	build    Build
}

func NewFollower(
	arrows arrowCatalog,
	runtime runtimeMarker,
	settings Settings,
	build Build,
) Follower {
	return &follower{arrows: arrows, runtime: runtime, settings: settings, build: build}
}

func (f *follower) IsOwn(
	ns domain.Namespace,
) bool {
	self, _ := metadata.GetSelfNamespaces()
	return strings.EqualFold(string(ns.BareNamespace()), string(self))
}

func (f *follower) Follow(
	ctx context.Context,
	channel string,
) (goBack func(
	ctx context.Context,
) error, err error,
) {
	if !f.build.isStamped() {
		return nil, apperrors.NewStateViolation("switch", "run by a build without a version")
	}
	ctx = context.WithoutCancel(ctx)
	previous, err := f.configure(channel)
	if err != nil {
		return nil, fmt.Errorf("follow %s: %w", channel, err)
	}
	if err := f.register(ctx, channel); err != nil {
		return nil, errors.Join(fmt.Errorf("follow %s: %w", channel, err), f.goBack(ctx, previous))
	}
	return func(ctx context.Context) error { return f.goBack(context.WithoutCancel(ctx), previous) }, nil
}

func (f *follower) configure(
	channel string,
) (previous string, err error) {
	err = f.settings.Edit(func(configured config.ConfigData) (config.ConfigData, bool) {
		previous = configured.Arrows.SelfUpdateChannel
		configured.Arrows.SelfUpdateChannel = channel
		return configured, previous != channel
	})
	return previous, err
}

func (f *follower) register(
	ctx context.Context,
	configured string,
) error {
	return EnsureRegistered(ctx, f.arrows, f.runtime, f.build.Version, f.build.Commit, Channel(configured, f.build.Channel))
}

func (f *follower) goBack(
	ctx context.Context,
	previous string,
) error {
	if _, err := f.configure(previous); err != nil {
		return fmt.Errorf("go back to the channel before: %w", err)
	}
	return f.register(ctx, previous)
}
