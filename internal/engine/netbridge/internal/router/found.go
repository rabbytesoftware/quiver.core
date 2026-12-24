package router

import "github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"

type found struct {
	strategies []strategies.Strategy
	search     int
}
