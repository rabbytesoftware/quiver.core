package assemblerinternal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/methodports"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (r *resolver) reservePorts(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	method string,
	runtime domainRuntime.ArrowRuntime,
	stored map[string]string,
	chosen map[string]string,
) (map[string]string, error) {
	if len(arrow.Netbridge) == 0 {
		return nil, nil
	}
	held, err := r.portNumbers(ctx, ns, arrow)
	if err != nil {
		return nil, err
	}
	used := r.portsFor(arrow, method, chosen)
	kept := r.portsThatStay(arrow, method, runtime)
	requested := slices.DeleteFunc(slices.Clone(used), func(port netbridge.PortDef) bool {
		return held[port.Name] != "" && slices.Contains(kept, port)
	})
	requests, err := requestsFor(requested, stored, chosen)
	if err != nil {
		return nil, err
	}
	refused := r.nb.Reserve(ctx, ns.String(), thatMayMove(requests, runtime.State, held))
	taken, isTaken := errors.AsType[*netbridge.PortTakenError](refused)
	if isTaken {
		return nil, fmt.Errorf("reserve ports: %w", refusalOf(taken))
	}
	numbers, err := r.portNumbers(ctx, ns, arrow)
	if err != nil {
		return nil, err
	}
	return numbers, requireReserved(ctx, ns, used, numbers, refused)
}

func refusalOf(
	taken *netbridge.PortTakenError,
) error {
	if taken.NotClosedYet {
		return apperrors.NewPortNotClosedYet(taken.Name, taken.Number)
	}
	return apperrors.NewPortTaken(taken.Name, taken.Number)
}

func thatMayMove(
	requests []netbridge.PortRequest,
	state domain.ArrowState,
	held map[string]string,
) []netbridge.PortRequest {
	if isIdle(state) {
		return requests
	}
	return slices.DeleteFunc(requests, func(request netbridge.PortRequest) bool { return keepsNumber(request, held) })
}

func keepsNumber(
	request netbridge.PortRequest,
	held map[string]string,
) bool {
	number := held[request.Name]
	return number != "" && (request.Chosen == 0 || strconv.Itoa(request.Chosen) == number)
}

func requireReserved(
	ctx context.Context,
	ns domain.Namespace,
	used []netbridge.PortDef,
	numbers map[string]string,
	refused error,
) error {
	missing := slices.IndexFunc(used, func(port netbridge.PortDef) bool {
		return port.Required && numbers[port.Name] == ""
	})
	if missing >= 0 {
		return fmt.Errorf("reserve required port %s: %w", used[missing].Name, refused)
	}
	if refused != nil {
		slog.WarnContext(ctx, "resolve variables: optional ports not reserved", "ns", ns, "err", refused)
	}
	return nil
}

func (r *resolver) portsFor(
	arrow *domain.Arrow,
	method string,
	chosen map[string]string,
) []netbridge.PortDef {
	named := methodports.MethodPorts(*arrow, arrow.Targets[r.os], method)
	return slices.DeleteFunc(slices.Clone(arrow.Netbridge), func(port netbridge.PortDef) bool {
		return chosen[port.Name] == "" && !slices.Contains(named, port)
	})
}

func (r *resolver) portsThatStay(
	arrow *domain.Arrow,
	method string,
	runtime domainRuntime.ArrowRuntime,
) []netbridge.PortDef {
	if method == domain.MethodStop || method == domain.MethodUninstall {
		return arrow.Netbridge
	}
	target := arrow.Targets[r.os]
	var inUse []netbridge.PortDef
	if !isIdle(runtime.State) {
		inUse = methodports.MethodPorts(*arrow, target, domain.MethodExecute)
	}
	if runtime.Execution != nil {
		inUse = append(inUse, methodports.MethodPorts(*arrow, target, runtime.Execution.Method)...)
	}
	return append(inUse, openedBy(arrow, runtime)...)
}

func openedBy(
	arrow *domain.Arrow,
	runtime domainRuntime.ArrowRuntime,
) []netbridge.PortDef {
	opened := runtime.Ports()
	return slices.DeleteFunc(slices.Clone(arrow.Netbridge), func(port netbridge.PortDef) bool {
		return !slices.Contains(opened, port.Name)
	})
}

func isIdle(
	state domain.ArrowState,
) bool {
	idle := []domain.ArrowState{
		"", domain.ArrowStateAbsent, domain.ArrowStateReady, domain.ArrowStateOutdated, domain.ArrowStateRemoved,
	}
	return slices.Contains(idle, state)
}

func requestsFor(
	ports []netbridge.PortDef,
	stored map[string]string,
	chosen map[string]string,
) ([]netbridge.PortRequest, error) {
	requests := make([]netbridge.PortRequest, len(ports))
	for i, port := range ports {
		number, err := chosenNumber(port.Name, chosen[port.Name])
		if err != nil {
			return nil, err
		}
		requests[i] = netbridge.PortRequest{
			Name:      port.Name,
			Protocol:  port.Protocol,
			Preferred: preferredNumber(port, stored[port.Name]),
			Chosen:    number,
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
		return 0, fmt.Errorf("%w: %s must be a port number from %d to %d, not %q",
			apperrors.ErrInvalidConfig, name, netbridge.MinPort, netbridge.MaxPort, value)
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

func (r *resolver) portNumbers(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) (map[string]string, error) {
	reserved, err := r.nb.Ports(ctx, ns.String())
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

func withoutPorts(
	arrow *domain.Arrow,
	vars map[string]string,
) map[string]string {
	others := maps.Clone(vars)
	maps.DeleteFunc(others, func(name, _ string) bool { return declaresPort(arrow, name) })
	return others
}

func declaresPort(
	arrow *domain.Arrow,
	name string,
) bool {
	return slices.ContainsFunc(arrow.Netbridge, func(port netbridge.PortDef) bool { return port.Name == name })
}
