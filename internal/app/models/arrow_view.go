package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ArrowView struct {
	Namespace domain.Namespace
	Metadata  domain.Arrow
	Versions  []VersionView
}

func VersionsOf(
	arrows []ArrowView,
) (versions []VersionView) {
	for _, arrow := range arrows {
		versions = append(versions, arrow.Versions...)
	}
	return versions
}
