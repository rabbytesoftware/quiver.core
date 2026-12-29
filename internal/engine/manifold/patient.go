package manifold

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers"
)

type Patient struct {
	Manifold
	waits throttle.Waits
}

func NewPatient(
	m Manifold,
) *Patient {
	return &Patient{Manifold: m, waits: throttle.Waits{Shortest: time.Minute}}
}

func (p *Patient) StillAsked(
	ns domain.Namespace,
) error {
	return resolvers.StillAsked(&p.waits, ns.CloneURL(), time.Now())
}

func (p *Patient) Snapshot(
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

func (p *Patient) ResolveFoundArrow(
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
