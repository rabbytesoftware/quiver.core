package app

import (
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/adapter"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	authdomain "github.com/rabbytesoftware/quiver.core/internal/domain/auth"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type facts struct {
	arrow       bind.Bound[domain.Arrow]
	runtime     bind.Bound[domainRuntime.ArrowRuntime]
	collection  bind.Bound[domain.Collection]
	pairingCode bind.Bound[authdomain.PairingCode]
	device      bind.Bound[authdomain.Device]
}

func openFacts(
	adapters *adapter.Container,
) (*facts, error) {
	arrow, err := newAsynx[domain.Arrow](adapters.Arrow)
	if err != nil {
		return nil, fmt.Errorf("asynx arrow: %w", err)
	}
	runtime, err := newAsynx[domainRuntime.ArrowRuntime](adapters.Runtime)
	if err != nil {
		return nil, fmt.Errorf("asynx runtime: %w", err)
	}
	collection, err := newAsynx[domain.Collection](adapters.Quiver)
	if err != nil {
		return nil, fmt.Errorf("asynx quiver: %w", err)
	}
	pairingCode, err := newAsynx[authdomain.PairingCode](adapters.PairingCode)
	if err != nil {
		return nil, fmt.Errorf("asynx pairingcode: %w", err)
	}
	device, err := newAsynx[authdomain.Device](adapters.Device)
	if err != nil {
		return nil, fmt.Errorf("asynx device: %w", err)
	}
	return &facts{arrow: arrow, runtime: runtime, collection: collection, pairingCode: pairingCode, device: device}, nil
}

func (f *facts) ready() {
	f.arrow.Ready()
	f.runtime.Ready()
	f.collection.Ready()
	f.pairingCode.Ready()
	f.device.Ready()
}
