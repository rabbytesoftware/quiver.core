package assemblerinternal

import (
	"cmp"
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type plannedPorts struct {
	held    Ports
	planned []netbridge.ReservedPort
}

func (p *plannedPorts) Reserve(
	_ context.Context,
	_ string,
	requests []netbridge.PortRequest,
) error {
	for _, request := range requests {
		p.planned = append(p.planned, netbridge.ReservedPort{
			Name:     request.Name,
			Protocol: request.Protocol,
			Number:   cmp.Or(request.Chosen, request.Preferred),
		})
	}
	return nil
}

func (p *plannedPorts) CheckNumbers(
	ctx context.Context,
	owner string,
	requests []netbridge.PortRequest,
) error {
	return p.held.CheckNumbers(ctx, owner, requests)
}

func (p *plannedPorts) Ports(
	ctx context.Context,
	owner string,
) ([]netbridge.ReservedPort, error) {
	held, err := p.held.Ports(ctx, owner)
	if err != nil {
		return nil, err
	}
	return append(held, p.planned...), nil
}
