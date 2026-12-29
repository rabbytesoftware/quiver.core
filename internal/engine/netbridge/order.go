package netbridge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

func (n *netbridgeService) Reserve(
	ctx context.Context,
	order netbridge.PortOrder,
) (map[string]string, error) {
	n.recording.Lock()
	defer n.recording.Unlock()
	held, err := n.numbersOf(ctx, order)
	if err != nil {
		return nil, err
	}
	requests, err := requestsOf(order, held)
	if err != nil {
		return nil, err
	}
	refused := n.reserveAll(ctx, order.Owner, requests)
	if _, isTaken := errors.AsType[*netbridge.PortTakenError](refused); isTaken {
		return nil, refused
	}
	numbers, err := n.numbersOf(ctx, order)
	if err != nil {
		return nil, err
	}
	return textsOf(numbers), requireReserved(ctx, order, numbers, refused)
}

func (n *netbridgeService) Preview(
	ctx context.Context,
	order netbridge.PortOrder,
) (map[string]string, error) {
	n.recording.Lock()
	defer n.recording.Unlock()
	err := n.checkChosen(ctx, order)
	if err != nil {
		return nil, err
	}
	numbers, err := n.numbersOf(ctx, order)
	if err != nil {
		return nil, err
	}
	requests, err := requestsOf(order, numbers)
	if err != nil {
		return nil, err
	}
	for _, request := range requests {
		numbers[request.Name] = cmp.Or(request.Chosen, numbers[request.Name], request.Preferred)
	}
	return textsOf(numbers), nil
}

func (n *netbridgeService) checkChosen(
	ctx context.Context,
	order netbridge.PortOrder,
) error {
	given := slices.DeleteFunc(slices.Clone(order.Declared), func(port netbridge.PortDef) bool {
		return order.Chosen[port.Name] == ""
	})
	requests, err := requestsFor(given, order)
	if err != nil || len(requests) == 0 {
		return err
	}
	return n.checkNumbers(ctx, order.Owner, requests)
}

func (n *netbridgeService) numbersOf(
	ctx context.Context,
	order netbridge.PortOrder,
) (map[string]int, error) {
	held, err := n.readModel.FindByOwner(ctx, order.Owner)
	if err != nil {
		return nil, fmt.Errorf("ports of %s: %w", order.Owner, err)
	}
	numbers := make(map[string]int, len(held))
	for _, port := range held {
		if declares(order, port.Name) {
			numbers[port.Name] = port.Port
		}
	}
	return numbers, nil
}

func declares(
	order netbridge.PortOrder,
	name string,
) bool {
	return slices.ContainsFunc(order.Declared, func(port netbridge.PortDef) bool { return port.Name == name })
}

func requestsOf(
	order netbridge.PortOrder,
	held map[string]int,
) ([]ports.Request, error) {
	asked := slices.DeleteFunc(slices.Clone(order.Declared), func(port netbridge.PortDef) bool {
		isKept := held[port.Name] != 0 && slices.Contains(order.InUse, port.Name)
		return isKept || !isUsed(order, port)
	})
	requests, err := requestsFor(asked, order)
	if err != nil || !order.IsRunning {
		return requests, err
	}
	return slices.DeleteFunc(requests, func(request ports.Request) bool { return keepsNumber(request, held) }), nil
}

func isUsed(
	order netbridge.PortOrder,
	port netbridge.PortDef,
) bool {
	return order.Chosen[port.Name] != "" || slices.Contains(order.Needed, port.Name)
}

func keepsNumber(
	request ports.Request,
	held map[string]int,
) bool {
	number := held[request.Name]
	return number != 0 && (request.Chosen == 0 || request.Chosen == number)
}

func requestsFor(
	asked []netbridge.PortDef,
	order netbridge.PortOrder,
) ([]ports.Request, error) {
	requests := make([]ports.Request, len(asked))
	for i, port := range asked {
		chosen, err := chosenNumber(port.Name, order.Chosen[port.Name])
		if err != nil {
			return nil, err
		}
		requests[i] = ports.Request{
			Name:      port.Name,
			Protocol:  port.Protocol,
			Preferred: preferredNumber(port, order.Stored[port.Name]),
			Chosen:    chosen,
		}
	}
	return requests, nil
}

func chosenNumber(
	name string,
	value string,
) (int, error) {
	if value == "" {
		return 0, nil
	}
	number, err := strconv.Atoi(value)
	if err != nil || number < netbridge.MinPort || number > netbridge.MaxPort {
		return 0, &netbridge.InvalidNumberError{Name: name, Value: value}
	}
	return number, nil
}

func preferredNumber(
	port netbridge.PortDef,
	stored string,
) int {
	number, err := strconv.Atoi(stored)
	if err != nil {
		return port.Default
	}
	return number
}

func requireReserved(
	ctx context.Context,
	order netbridge.PortOrder,
	numbers map[string]int,
	refused error,
) error {
	missing := slices.IndexFunc(order.Declared, func(port netbridge.PortDef) bool {
		return port.Required && isUsed(order, port) && numbers[port.Name] == 0
	})
	if missing >= 0 {
		return fmt.Errorf("reserve required port %s: %w", order.Declared[missing].Name, refused)
	}
	if refused != nil {
		slog.WarnContext(ctx, "netbridge: optional ports not reserved", "owner", order.Owner, "err", refused)
	}
	return nil
}

func textsOf(
	numbers map[string]int,
) map[string]string {
	texts := make(map[string]string, len(numbers))
	for name, number := range numbers {
		texts[name] = strconv.Itoa(number)
	}
	return texts
}
