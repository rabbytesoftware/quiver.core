package runtime

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type DepSyncInfo struct {
	AddedDeps   []domain.Namespace
	RemovedDeps []domain.Namespace
	LeftDeps    []domain.Namespace
	KeptDeps    []domain.Namespace
}

func (i DepSyncInfo) All() []domain.Namespace {
	return compacted(i.AddedDeps, i.RemovedDeps, i.LeftDeps, i.KeptDeps)
}

func (i DepSyncInfo) Unkept() []domain.Namespace {
	touched := compacted(i.AddedDeps, i.RemovedDeps, i.LeftDeps)
	return slices.DeleteFunc(touched, func(name domain.Namespace) bool {
		return slices.Contains(i.KeptDeps, name)
	})
}

func compacted(
	lists ...[]domain.Namespace,
) []domain.Namespace {
	names := slices.Concat(lists...)
	slices.Sort(names)
	return slices.Compact(names)
}
