package manifold

import (
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/internal/published"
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
