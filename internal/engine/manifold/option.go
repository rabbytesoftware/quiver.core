package manifold

import (
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

type Option func(*manifold)

func WithFletcher(
	enabled bool,
) Option {
	return func(m *manifold) {
		m.fl = nil
		if enabled {
			m.fl = fletcher.New(m.hosts, fletcher.Releases{
				LatestStable:  m.ResolveLatestStable,
				Channels:      m.ListChannels,
				DefaultBranch: m.ResolveDefaultBranch,
			}, m.timeout)
		}
	}
}

func WithCloneFolder(
	folder string,
) Option {
	return func(
		m *manifold,
	) {
		m.rsv = resolver.New(m.timeout, m.hosts, folder)
	}
}
