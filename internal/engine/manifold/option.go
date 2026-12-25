package manifold

import (
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/internal/published"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

type Option func(*manifold)

func WithFletcher(
	enabled bool,
) Option {
	if !enabled {
		return (*manifold).dropFletcher
	}
	return (*manifold).buildFletcher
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

func RemoveLeftClones(
	folder string,
) error {
	return resolver.RemoveLeftClones(folder)
}

func (m *manifold) dropFletcher() {
	m.fl = nil
}

func (m *manifold) buildFletcher() {
	releases := published.New(m.snapshots)
	m.fl = fletcher.New(m.hosts, fletcher.Releases{
		LatestStable:  releases.LatestStable,
		Channels:      m.ListChannels,
		DefaultBranch: releases.DefaultBranch,
	}, m.timeout)
}
