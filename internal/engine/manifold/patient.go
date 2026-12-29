package manifold

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers"
)

type Patient interface {
	Manifold

	StillAsked(
		ns domain.Namespace,
	) error
}

type patient struct {
	Manifold
	waits throttle.Waits
}

func NewPatient(
	m Manifold,
) Patient {
	return &patient{Manifold: m, waits: throttle.Waits{Shortest: time.Minute}}
}

func (p *patient) StillAsked(
	ns domain.Namespace,
) error {
	return resolvers.StillAsked(&p.waits, ns.CloneURL(), time.Now())
}

func (p *patient) Snapshot(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RefSnapshot, error) {
	if err := p.StillAsked(ns); err != nil {
		return domain.RefSnapshot{}, err
	}
	snap, err := p.Manifold.Snapshot(ctx, ns)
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
	arrow, raw, filename, err := p.Manifold.ResolveFoundArrow(ctx, ns)
	p.waits.Note(ns.Domain(), err, time.Now())
	return arrow, raw, filename, err
}
