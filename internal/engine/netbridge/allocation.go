package netbridge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

func (n *netbridgeService) Reserve(
	ctx context.Context,
	owner string,
	requests []netbridge.PortRequest,
) error {
	n.recording.Lock()
	defer n.recording.Unlock()
	held, err := n.readModel.FindByOwner(ctx, owner)
	if err != nil {
		return fmt.Errorf("reserve for %s: %w", owner, err)
	}
	leaving := slices.DeleteFunc(held, func(port ports.PortAllocation) bool { return !isLeft(port, requests) })
	err = n.refuseUnlessFree(ctx, owner, requests, leaving)
	if err != nil {
		return fmt.Errorf("reserve for %s: %w", owner, err)
	}
	var failed []error
	for _, port := range leaving {
		failed = append(failed, n.giveUp(ctx, port))
	}
	for _, request := range chosenFirst(requests) {
		failed = append(failed, n.reserve(ctx, owner, request))
	}
	return errors.Join(failed...)
}

func chosenFirst(
	requests []netbridge.PortRequest,
) []netbridge.PortRequest {
	isChosen := func(request netbridge.PortRequest) bool { return request.Chosen != 0 }
	others := slices.DeleteFunc(slices.Clone(requests), isChosen)
	chosen := slices.DeleteFunc(slices.Clone(requests), func(request netbridge.PortRequest) bool { return !isChosen(request) })
	return append(chosen, others...)
}

func isLeft(
	port ports.PortAllocation,
	requests []netbridge.PortRequest,
) bool {
	return slices.ContainsFunc(requests, func(request netbridge.PortRequest) bool {
		return request.Name == port.Name && request.Chosen != 0 && request.Chosen != port.Port
	})
}

func (n *netbridgeService) refuseUnlessFree(
	ctx context.Context,
	owner string,
	requests []netbridge.PortRequest,
	leaving []ports.PortAllocation,
) error {
	var refused []error
	chosen := slices.DeleteFunc(chosenFirst(requests), func(request netbridge.PortRequest) bool { return request.Chosen == 0 })
	for i, request := range chosen {
		refused = append(refused, n.refusal(ctx, owner, request, chosen[:i], leaving))
	}
	return errors.Join(refused...)
}

func (n *netbridgeService) refusal(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
	before []netbridge.PortRequest,
	leaving []ports.PortAllocation,
) error {
	free, err := n.isFree(ctx, owner, request, request.Chosen, leaving)
	if err != nil {
		return err
	}
	isTwice := slices.ContainsFunc(before, func(other netbridge.PortRequest) bool { return other.Chosen == request.Chosen })
	if isTwice || !free {
		return &netbridge.PortTakenError{Name: request.Name, Number: request.Chosen}
	}
	return nil
}

func (n *netbridgeService) giveUp(
	ctx context.Context,
	port ports.PortAllocation,
) error {
	if !port.Open {
		err := n.record(ctx, commands.DeallocatePort{Port: port.Port})
		if err != nil {
			return fmt.Errorf("give up port %d: %w", port.Port, err)
		}
		return nil
	}
	err := n.record(ctx, commands.ReassignPort{Port: port.Port, OwnerKey: port.OwnerKey})
	if err != nil {
		return fmt.Errorf("give up port %d: %w", port.Port, err)
	}
	delete(n.wanted, port.Port)
	n.settleLater(ctx, port)
	return nil
}

func (n *netbridgeService) reserve(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
) error {
	held, err := n.readModel.FindByName(ctx, owner, request.Name)
	if err != nil {
		return fmt.Errorf("reserve %s: %w", request.Name, err)
	}
	if held == nil {
		return n.allocate(ctx, owner, request)
	}
	if n.isKept(*held, request) {
		return nil
	}
	err = n.giveUp(ctx, *held)
	if err != nil {
		return fmt.Errorf("reserve %s: %w", request.Name, err)
	}
	if held.Protocol != request.Protocol {
		request.Preferred = held.Port
	}
	return n.allocate(ctx, owner, request)
}

func (n *netbridgeService) allocate(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
) error {
	number, err := n.pick(ctx, owner, request)
	if err != nil {
		return fmt.Errorf("reserve %s: %w", request.Name, err)
	}
	err = n.claim(ctx, owner, request, number)
	if err != nil {
		return fmt.Errorf("reserve %s: %w", request.Name, err)
	}
	return nil
}

func (n *netbridgeService) isKept(
	held ports.PortAllocation,
	request netbridge.PortRequest,
) bool {
	_, wanted := n.wanted[held.Port]
	return wanted || held.Protocol == request.Protocol && !isListenedOn(held.Port, held.Protocol)
}

func (n *netbridgeService) pick(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
) (int, error) {
	if request.Chosen != 0 {
		return request.Chosen, nil
	}
	if request.Preferred != 0 {
		free, err := n.isFree(ctx, owner, request, request.Preferred, nil)
		if err != nil || free && mayListen(request.Preferred, request.Protocol) {
			return request.Preferred, err
		}
	}
	for number := n.portStart; number <= n.portEnd; number++ {
		free, err := n.isFree(ctx, owner, request, number, nil)
		if err != nil || free && mayListen(number, request.Protocol) {
			return number, err
		}
	}
	return 0, ErrNoPortAvailable
}

func (n *netbridgeService) claim(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
	number int,
) error {
	own, err := n.readModel.FindByPort(ctx, number)
	if err != nil {
		return err
	}
	if own != nil && own.Protocol == request.Protocol {
		return n.record(ctx, commands.ReassignPort{Port: number, OwnerKey: owner, Name: request.Name})
	}
	if own != nil {
		err = n.record(ctx, commands.DeallocatePort{Port: number})
	}
	if err != nil {
		return err
	}
	return n.record(ctx, commands.AllocatePort{
		Port:     number,
		Protocol: request.Protocol,
		OwnerKey: owner,
		Name:     request.Name,
	})
}

func (n *netbridgeService) isFree(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
	number int,
	leaving []ports.PortAllocation,
) (bool, error) {
	if number < netbridge.MinPort || number > netbridge.MaxPort {
		return false, fmt.Errorf("%w: %d", ErrPortOutOfRange, number)
	}
	err := n.catchUp(ctx, number)
	if err != nil {
		return false, err
	}
	known, err := n.readModel.FindByPort(ctx, number)
	if err != nil {
		return false, err
	}
	if known != nil && !isAvailable(*known, owner, request, leaving) {
		return false, nil
	}
	return !isListenedOn(number, request.Protocol), nil
}

func isAvailable(
	known ports.PortAllocation,
	owner string,
	request netbridge.PortRequest,
	leaving []ports.PortAllocation,
) bool {
	closesFirst := known.Open && known.Protocol != request.Protocol
	hasNoOtherUse := known.Name == "" || known.Name == request.Name || slices.Contains(leaving, known)
	return known.OwnerKey == owner && hasNoOtherUse && !closesFirst
}

func (n *netbridgeService) catchUp(
	ctx context.Context,
	number int,
) error {
	known, err := n.readModel.FindByPort(ctx, number)
	if err != nil || known != nil {
		return err
	}
	claimed, err := n.ax.Get(ctx, strconv.Itoa(number))
	if errors.Is(err, asynxModels.ErrNotFound) {
		return nil
	}
	if err != nil || claimed.Port == 0 {
		return err
	}
	return n.readModel.Save(ctx, claimed)
}
