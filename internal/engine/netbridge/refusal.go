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
	known := numbers{held: held, leaving: leavingOf(held, requests), untried: untried}
	var refused []error
	for i, request := range requests {
		refused = append(refused, n.refuseRequest(ctx, owner, request, requests[:i], known))
	}
	return errors.Join(refused...)
}

func (n *netbridgeService) refuseRequest(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
	before []netbridge.PortRequest,
	known numbers,
) error {
	stays := slices.IndexFunc(known.held, func(port ports.PortAllocation) bool { return isStaying(port, request) })
	if stays >= 0 {
		return n.refuseToKeep(known.held[stays], request, known.untried)
	}
	return n.refuseToMove(ctx, owner, request, before, known)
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
	if n.closesFirst(held, request.Protocol) {
		return &netbridge.PortTakenError{Name: request.Name, Number: held.Port, NotClosedYet: true}
	}
	if isListenedOnByAnother(held.Port, request.Protocol, untried) {
		return &netbridge.PortTakenError{Name: request.Name, Number: held.Port}
	}
	return nil
}

func (n *netbridgeService) closesFirst(
	held ports.PortAllocation,
	protocol netbridge.Protocol,
) bool {
	return n.forwards && held.Open && held.Protocol != protocol
}

func (n *netbridgeService) refuseToMove(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
	before []netbridge.PortRequest,
	known numbers,
) error {
	if request.Chosen == 0 {
		return nil
	}
	claimed, err := n.claimOn(ctx, owner, request, request.Chosen, known.leaving)
	if err != nil {
		return err
	}
	isTwice := slices.ContainsFunc(before, func(other netbridge.PortRequest) bool { return other.Chosen == request.Chosen })
	if claimed == notClosedYet && !isTwice {
		return &netbridge.PortTakenError{Name: request.Name, Number: request.Chosen, NotClosedYet: true}
	}
	if isTwice || claimed == claimedByAnother || isListenedOnByAnother(request.Chosen, request.Protocol, known.untried) {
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
