package storage

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	ProvenanceInstalled  = "installed"
	ProvenanceDependency = "dependency"
	ProvenanceCollection = "collection"
)

type ViewModel struct {
	Namespace  domain.Namespace
	Metadata   domain.Arrow
	Versions   []VersionRef
	Provenance string
}

func (vm *ViewModel) Version(
	ns domain.Namespace,
) (VersionRef, bool) {
	i := slices.IndexFunc(vm.Versions, func(v VersionRef) bool { return v.answersTo(ns) })
	if i < 0 {
		return VersionRef{}, false
	}
	return vm.Versions[i], true
}
