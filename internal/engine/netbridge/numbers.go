package netbridge

import "github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"

type numbers struct {
	held    []ports.PortAllocation
	leaving []ports.PortAllocation
	untried []ports.PortAllocation
}
