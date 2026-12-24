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
		return dropFletcher
	}
	return buildFletcher
}

func dropFletcher(
	m *manifold,
) {
	m.fl = nil
}

func buildFletcher(
	m *manifold,
) {
	releases := published.New(m.snapshots)
	m.fl = fletcher.New(m.hosts, fletcher.Releases{
		LatestStable:  releases.LatestStable,
		Channels:      m.ListChannels,
		DefaultBranch: releases.DefaultBranch,
	}, m.timeout)
}
