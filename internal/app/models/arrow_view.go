package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ArrowView struct {
	Namespace domain.Namespace
	Metadata  domain.Arrow
	Versions  []VersionView
}

func VersionsOf(
	views []ArrowView,
) (versions []domain.Arrow) {
	for _, view := range views {
		versions = append(versions, view.versions()...)
	}
	return versions
}

func (v ArrowView) versions() []domain.Arrow {
	versions := make([]domain.Arrow, len(v.Versions))
	for i, version := range v.Versions {
		versions[i] = version.Metadata
		versions[i].Namespace = version.Namespace
	}
	return versions
}
