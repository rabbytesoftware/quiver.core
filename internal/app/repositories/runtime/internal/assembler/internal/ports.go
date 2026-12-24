package assemblerinternal

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/methodports"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

func (v *variables) reservePorts(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	method string,
	known map[string]string,
) (map[string]string, error) {
	if v.ports == nil || len(arrow.Netbridge) == 0 {
		return nil, nil
	}
	used := methodports.MethodPorts(*arrow, arrow.Targets[v.os], method)
	refused := v.ports.Reserve(ctx, ns.String(), requestsFor(used, known))
	numbers, err := v.portNumbers(ctx, ns, arrow)
	if err != nil {
		return nil, err
	}
	missing := slices.IndexFunc(used, func(port netbridge.PortDef) bool {
		return port.Required && numbers[port.Name] == ""
	})
	if missing >= 0 {
		return nil, fmt.Errorf("reserve required port %s: %w", used[missing].Name, refused)
	}
	if refused != nil {
		slog.WarnContext(ctx, "resolve variables: optional ports not reserved", "ns", ns, "err", refused)
	}
	return numbers, nil
}

func requestsFor(
	ports []netbridge.PortDef,
	known map[string]string,
) []netbridge.PortRequest {
	requests := make([]netbridge.PortRequest, len(ports))
	for i, port := range ports {
		requests[i] = netbridge.PortRequest{
			Name:      port.Name,
			Protocol:  port.Protocol,
			Preferred: preferredNumber(port, known[port.Name]),
		}
	}
	return requests
}

func preferredNumber(
	port netbridge.PortDef,
	known string,
) int {
	number, err := strconv.Atoi(known)
	if err != nil {
		return port.Default
	}
	return number
}

func (v *variables) portNumbers(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) (map[string]string, error) {
	reserved, err := v.ports.Ports(ctx, ns.String())
	if err != nil {
		return nil, fmt.Errorf("read reserved ports: %w", err)
	}
	reserved = slices.DeleteFunc(reserved, func(port netbridge.ReservedPort) bool {
		return !declaresPort(arrow, port.Name)
	})
	numbers := make(map[string]string, len(reserved))
	for _, port := range reserved {
		numbers[port.Name] = strconv.Itoa(port.Number)
	}
	return numbers, nil
}

func declaresPort(
	arrow *domain.Arrow,
	name string,
) bool {
	return slices.ContainsFunc(arrow.Netbridge, func(port netbridge.PortDef) bool { return port.Name == name })
}
