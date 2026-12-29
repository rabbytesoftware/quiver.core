package ports

import "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"

type Request struct {
	Name      string
	Protocol  netbridge.Protocol
	Preferred int
	Chosen    int
}
