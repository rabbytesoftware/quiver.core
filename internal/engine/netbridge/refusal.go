package netbridge

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

func (n *netbridgeService) CheckNumbers(
	ctx context.Context,
	owner string,
	requests []netbridge.PortRequest,
) error {
	n.recording.Lock()
	defer n.recording.Unlock()
	held, err := n.readModel.FindByOwner(ctx, owner)
	if err != nil {
		return fmt.Errorf("check the numbers for %s: %w", owner, err)
	}
	err = n.refuse(ctx, owner, requests, held, held)
	if err != nil {
		return fmt.Errorf("check the numbers for %s: %w", owner, err)
	}
	return nil
}

func (n *netbridgeService) refuse(
	ctx context.Context,
	owner string,
	requests []netbridge.PortRequest,
	held []ports.PortAllocation,
	untried []ports.PortAllocation,
) error {
	var refused []error
	for i := range requests {
		refused = append(refused, n.refuseAt(ctx, owner, requests, i, held, untried))
	}
	return errors.Join(refused...)
}

func (n *netbridgeService) refuseAt(
	ctx context.Context,
	owner string,
	requests []netbridge.PortRequest,
	i int,
	held []ports.PortAllocation,
	untried []ports.PortAllocation,
) error {
	request := requests[i]
	stays := slices.IndexFunc(held, func(port ports.PortAllocation) bool { return isStaying(port, request) })
	if stays >= 0 {
		return n.refuseToKeep(held[stays], request, untried)
	}
	return n.refuseToMove(ctx, owner, request, requests[:i], leavingOf(held, requests), untried)
}

func leavingOf(
	held []ports.PortAllocation,
	requests []netbridge.PortRequest,
) []ports.PortAllocation {
	return slices.DeleteFunc(slices.Clone(held), func(port ports.PortAllocation) bool { return !isLeft(port, requests) })
}

func isLeft(
	port ports.PortAllocation,
	requests []netbridge.PortRequest,
) bool {
	return slices.ContainsFunc(requests, func(request netbridge.PortRequest) bool {
		return request.Name == port.Name && !isStaying(port, request)
	})
}

func isStaying(
	port ports.PortAllocation,
	request netbridge.PortRequest,
) bool {
	return request.Name == port.Name && (request.Chosen == 0 || request.Chosen == port.Port)
}

func (n *netbridgeService) refuseToKeep(
	held ports.PortAllocation,
	request netbridge.PortRequest,
	untried []ports.PortAllocation,
) error {
	if n.needs(held.Port) {
		return nil
	}
	closesFirst := held.Open && held.Protocol != request.Protocol
	if closesFirst || isListenedOnByAnother(held.Port, request.Protocol, untried) {
		return &netbridge.PortTakenError{Name: request.Name, Number: held.Port}
	}
	return nil
}

func (n *netbridgeService) refuseToMove(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
	before []netbridge.PortRequest,
	leaving []ports.PortAllocation,
	untried []ports.PortAllocation,
) error {
	if request.Chosen == 0 {
		return nil
	}
	unclaimed, err := n.isUnclaimed(ctx, owner, request, request.Chosen, leaving)
	if err != nil {
		return err
	}
	isTwice := slices.ContainsFunc(before, func(other netbridge.PortRequest) bool { return other.Chosen == request.Chosen })
	if isTwice || !unclaimed || isListenedOnByAnother(request.Chosen, request.Protocol, untried) {
		return &netbridge.PortTakenError{Name: request.Name, Number: request.Chosen}
	}
	return nil
}

func isListenedOnByAnother(
	number int,
	protocol netbridge.Protocol,
	untried []ports.PortAllocation,
) bool {
	isUntried := slices.ContainsFunc(untried, func(port ports.PortAllocation) bool { return port.Port == number })
	return !isUntried && isListenedOn(number, protocol)
}

func (n *netbridgeService) needs(
	number int,
) bool {
	_, wanted := n.wanted[number]
	return wanted
}
