package openports

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/methodports"
)

func OpenPorts(
	arrow domain.Arrow,
	target domain.Target,
	method string,
) []string {
	switch method {
	case domain.MethodInstall, domain.MethodUpdate, domain.MethodStop, domain.MethodUninstall:
		return nil
	default:
		return namesOf(arrow, target, method)
	}
}

func namesOf(
	arrow domain.Arrow,
	target domain.Target,
	method string,
) (names []string) {
	for _, port := range methodports.MethodPorts(arrow, target, method) {
		names = append(names, port.Name)
	}
	return names
}

func NoPorts(
	domain.Arrow,
	domain.Target,
	string,
) []string {
	return nil
}
