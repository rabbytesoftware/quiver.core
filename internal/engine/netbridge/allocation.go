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
	err = n.refuse(ctx, owner, requests, held, nil)
	if err != nil {
		return fmt.Errorf("reserve for %s: %w", owner, err)
	}
	var failed []error
	for _, port := range leavingOf(held, requests) {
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
	if held.Protocol == request.Protocol || n.needs(held.Port) {
		return nil
	}
	err = n.claim(ctx, owner, request, held.Port)
	if err != nil {
		return fmt.Errorf("reserve %s: %w", request.Name, err)
	}
	return nil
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

func (n *netbridgeService) pick(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
) (int, error) {
	if request.Chosen != 0 {
		return request.Chosen, nil
	}
	if request.Preferred != 0 {
		free, err := n.isFree(ctx, owner, request, request.Preferred)
		if err != nil || free {
			return request.Preferred, err
		}
	}
	for number := n.portStart; number <= n.portEnd; number++ {
		free, err := n.isFree(ctx, owner, request, number)
		if err != nil || free {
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
) (bool, error) {
	claimed, err := n.claimOn(ctx, owner, request, number, nil)
	if err != nil || claimed != unclaimed {
		return false, err
	}
	return !isListenedOn(number, request.Protocol) && mayListen(number, request.Protocol), nil
}

func (n *netbridgeService) claimOn(
	ctx context.Context,
	owner string,
	request netbridge.PortRequest,
	number int,
	leaving []ports.PortAllocation,
) (claim, error) {
	if number < netbridge.MinPort || number > netbridge.MaxPort {
		return claimedByAnother, fmt.Errorf("%w: %d", ErrPortOutOfRange, number)
	}
	err := n.catchUp(ctx, number)
	if err != nil {
		return claimedByAnother, err
	}
	known, err := n.readModel.FindByPort(ctx, number)
	if err != nil {
		return claimedByAnother, err
	}
	if known == nil {
		return unclaimed, nil
	}
	return n.claimOf(*known, owner, request, leaving), nil
}

func (n *netbridgeService) claimOf(
	known ports.PortAllocation,
	owner string,
	request netbridge.PortRequest,
	leaving []ports.PortAllocation,
) claim {
	hasNoOtherUse := known.Name == "" || known.Name == request.Name || slices.Contains(leaving, known)
	if known.OwnerKey != owner || !hasNoOtherUse {
		return claimedByAnother
	}
	if n.closesFirst(known, request.Protocol) {
		return notClosedYet
	}
	return unclaimed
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
