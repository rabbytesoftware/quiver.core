package uncatalogued

import (
	"context"
	"fmt"

	"golang.org/x/sync/singleflight"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Uncatalogued interface {
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
}

type uncatalogued struct {
	refless  func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error)
	atRef    func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error)
	atTarget func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, bool)
	flights  singleflight.Group
}

func New(
	refless func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error),
	atRef func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error),
	atTarget func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, bool),
) Uncatalogued {
	return &uncatalogued{refless: refless, atRef: atRef, atTarget: atTarget}
}

func (u *uncatalogued) Resolve(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	shared, err, _ := u.flights.Do(ns.String(), func() (any, error) {
		return u.resolve(context.WithoutCancel(ctx), ns)
	})
	if err != nil {
		return nil, err
	}
	arrow := *shared.(*domain.Arrow)
	return &arrow, nil
}

func (u *uncatalogued) resolve(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if ns.Ref() == "" {
		return u.refless(ctx, ns)
	}

	arrow, err := u.named(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("reader resolve manifest: %w", err)
	}
	arrow.Namespace = ns
	return arrow, nil
}

func (u *uncatalogued) named(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	arrow, err := u.atRef(ctx, ns)
	if err == nil {
		return arrow, nil
	}
	if selected, ok := u.atTarget(ctx, ns); ok {
		return selected, nil
	}
	return nil, err
}
