package dto

import (
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

// InstalledVersionItemDTO is one namespace@selector of a catalog entry. Ref is
// the selector the row is filed under and is always set; ResolvedRef is the ref
// it installed, empty until it resolved one.
type InstalledVersionItemDTO struct {
	Ref         string `json:"ref" yaml:"ref"`
	ResolvedRef string `json:"resolved_ref" yaml:"resolved_ref"`
	State       string `json:"state" yaml:"state"`
	InstalledAt string `json:"installed_at,omitempty" yaml:"installed_at,omitempty"`
	LastUsedAt  string `json:"last_used_at,omitempty" yaml:"last_used_at,omitempty"`
}

type ArrowListItemDTO struct {
	Namespace      string                      `json:"namespace" yaml:"namespace"`
	Name           string                      `json:"name" yaml:"name"`
	Description    string                      `json:"description" yaml:"description"`
	Tags           []string                    `json:"tags" yaml:"tags"`
	Media          domain.ArrowMedia           `json:"media" yaml:"media"`
	Versions       []InstalledVersionItemDTO   `json:"versions" yaml:"versions"`
	Origin         string                      `json:"origin" yaml:"origin"`
	Confidence     string                      `json:"confidence,omitempty" yaml:"confidence,omitempty"`
	HostConfidence string                      `json:"host_confidence,omitempty" yaml:"host_confidence,omitempty"`
	CompatibleOS   []string                    `json:"compatible_os,omitzero" yaml:"compatible_os,omitempty"`
	Stars          *int                        `json:"stars,omitempty" yaml:"stars,omitempty"`
	Extends        string                      `json:"extends,omitempty" yaml:"extends,omitempty"`
	ExtensionType  string                      `json:"extension_type,omitempty" yaml:"extension_type,omitempty"`
	Accepts        []extension.AcceptedTypeDTO `json:"accepts,omitempty" yaml:"accepts,omitempty"`
	Parent         string                      `json:"parent,omitempty" yaml:"parent,omitempty"`
}

func ArrowListItemDTOFrom(
	a models.ArrowListDTO,
) ArrowListItemDTO {
	return ArrowListItemDTO{
		Namespace:      string(a.Namespace),
		Name:           a.Name,
		Description:    a.Description,
		Tags:           a.Tags,
		Media:          a.Media,
		Versions:       installedVersionItems(a.Versions),
		Origin:         a.Origin,
		Confidence:     a.Confidence,
		HostConfidence: a.HostConfidence,
		CompatibleOS:   platformNames(a.CompatibleOS),
		Stars:          a.Stars,
		Parent:         string(a.Parent),
		Extends:        a.Extends.String(),
		ExtensionType:  a.ExtensionType,
		Accepts:        extension.AcceptedTypeDTOsFrom(a.Accepts),
	}
}

func installedVersionItems(
	versions []models.InstalledVersionDTO,
) []InstalledVersionItemDTO {
	items := make([]InstalledVersionItemDTO, 0, len(versions))
	for _, version := range versions {
		items = append(items, InstalledVersionItemDTO{
			Ref:         version.Ref,
			ResolvedRef: version.ResolvedRef,
			State:       string(version.State),
			InstalledAt: timestampOf(version.InstalledAt),
			LastUsedAt:  timestampOf(version.LastUsedAt),
		})
	}
	return items
}
