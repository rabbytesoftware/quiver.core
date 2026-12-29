package netbridge

import (
	"cmp"
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

var (
	IsListenedOn = isListenedOn
	MayListen    = mayListen
	IsTaken      = isTaken
	IsAnswered   = isAnswered
)

const DefaultLease = defaultLease

func HeldAs(
	ctx context.Context,
	bridge Netbridge,
	number int,
) (protocol netbridge.Protocol, isOpen bool) {
	n := bridge.(*netbridgeService)
	held, err := n.readModel.FindByPort(ctx, number)
	if err != nil || held == nil {
		return "", false
	}
	return held.Protocol, n.isWanted(number) && n.router.IsOpen(number)
}

type ReservedPort struct {
	Name   string
	Number int
}

func ReserveAll(
	ctx context.Context,
	bridge Netbridge,
	owner string,
	requests []ports.Request,
) error {
	n := bridge.(*netbridgeService)
	n.recording.Lock()
	defer n.recording.Unlock()
	return n.reserveAll(ctx, owner, requests)
}

func CheckNumbers(
	ctx context.Context,
	bridge Netbridge,
	owner string,
	requests []ports.Request,
) error {
	n := bridge.(*netbridgeService)
	n.recording.Lock()
	defer n.recording.Unlock()
	return n.checkNumbers(ctx, owner, requests)
}

func OpenExactly(
	ctx context.Context,
	bridge Netbridge,
	owner string,
	names []string,
) error {
	return bridge.(*netbridgeService).openExactly(ctx, owner, names)
}

func StopRenewal(
	ctx context.Context,
	bridge Netbridge,
) error {
	return bridge.(*netbridgeService).renewal.Stop(ctx)
}

func PortsOf(
	ctx context.Context,
	bridge Netbridge,
	owner string,
) ([]ReservedPort, error) {
	held, err := bridge.(*netbridgeService).readModel.FindByOwner(ctx, owner)
	if err != nil {
		return nil, err
	}
	held = slices.DeleteFunc(held, func(port ports.PortAllocation) bool { return port.Name == "" })
	reserved := make([]ReservedPort, len(held))
	for i, port := range held {
		reserved[i] = ReservedPort{Name: port.Name, Number: port.Port}
	}
	slices.SortFunc(reserved, func(a, b ReservedPort) int { return cmp.Compare(a.Number, b.Number) })
	return reserved, nil
}
