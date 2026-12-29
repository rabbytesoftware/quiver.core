package methodports

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func PortOrder(
	arrow domain.Arrow,
	target domain.Target,
	method string,
	runtime domainRuntime.ArrowRuntime,
) netbridge.PortOrder {
	return netbridge.PortOrder{
		Declared:  arrow.Netbridge,
		Needed:    namesOf(MethodPorts(arrow, target, method)),
		InUse:     inUse(arrow, target, method, runtime),
		IsRunning: !isIdle(runtime.State),
	}
}

func inUse(
	arrow domain.Arrow,
	target domain.Target,
	method string,
	runtime domainRuntime.ArrowRuntime,
) (names []string) {
	if method == domain.MethodStop || method == domain.MethodUninstall {
		return namesOf(arrow.Netbridge)
	}
	if !isIdle(runtime.State) {
		names = namesOf(MethodPorts(arrow, target, domain.MethodExecute))
	}
	if runtime.Execution != nil {
		names = append(names, namesOf(MethodPorts(arrow, target, runtime.Execution.Method))...)
	}
	return append(names, runtime.Ports()...)
}

func isIdle(
	state domain.ArrowState,
) bool {
	idle := []domain.ArrowState{
		"", domain.ArrowStateAbsent, domain.ArrowStateReady, domain.ArrowStateOutdated, domain.ArrowStateRemoved,
	}
	return slices.Contains(idle, state)
}

func namesOf(
	ports []netbridge.PortDef,
) (names []string) {
	for _, port := range ports {
		names = append(names, port.Name)
	}
	return names
}
