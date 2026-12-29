package patience

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers"
)

type Patient interface {
	StillAsked(
		ns domain.Namespace,
	) error

	Snapshot(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RefSnapshot, error)

	ResolveFoundArrow(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, []byte, string, error)
}

type source interface {
	Snapshot(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.RefSnapshot, error)

	ResolveFoundArrow(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, []byte, string, error)
}

type patient struct {
	source source
	waits  throttle.Waits
}

func New(
	manifests source,
) Patient {
	return &patient{source: manifests, waits: throttle.NewWaits(time.Minute)}
}

func (p *patient) StillAsked(
	ns domain.Namespace,
) error {
	return resolvers.StillAsked(p.waits, ns.CloneURL(), time.Now())
}

func (p *patient) Snapshot(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RefSnapshot, error) {
	if err := p.StillAsked(ns); err != nil {
		return domain.RefSnapshot{}, err
	}
	snap, err := p.source.Snapshot(ctx, ns)
	p.waits.Note(ns.Domain(), err, time.Now())
	return snap, err
}

func (p *patient) ResolveFoundArrow(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	if err := p.StillAsked(ns); err != nil {
		return nil, nil, "", err
	}
	arrow, raw, filename, err := p.source.ResolveFoundArrow(ctx, ns)
	p.waits.Note(ns.Domain(), err, time.Now())
	return arrow, raw, filename, err
}
