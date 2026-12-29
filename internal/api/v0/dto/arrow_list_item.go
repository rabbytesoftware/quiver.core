package dto

import (
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type InstalledVersionItemDTO struct {
	Ref         string `json:"ref" yaml:"ref"`
	ResolvedRef string `json:"resolved_ref" yaml:"resolved_ref"`
	State       string `json:"state" yaml:"state"`
	InstalledAt string `json:"installed_at,omitempty" yaml:"installed_at,omitempty"`
	LastUsedAt  string `json:"last_used_at,omitempty" yaml:"last_used_at,omitempty"`
}

type ArrowListItemDTO struct {
	extension.DTO `yaml:",inline"`

	Namespace      string                    `json:"namespace" yaml:"namespace"`
	Name           string                    `json:"name" yaml:"name"`
	Description    string                    `json:"description" yaml:"description"`
	Tags           []string                  `json:"tags" yaml:"tags"`
	Media          domain.ArrowMedia         `json:"media" yaml:"media"`
	Versions       []InstalledVersionItemDTO `json:"versions" yaml:"versions"`
	Origin         string                    `json:"origin" yaml:"origin"`
	Confidence     string                    `json:"confidence,omitempty" yaml:"confidence,omitempty"`
	HostConfidence string                    `json:"host_confidence,omitempty" yaml:"host_confidence,omitempty"`
	CompatibleOS   []string                  `json:"compatible_os,omitzero" yaml:"compatible_os,omitempty"`
	Stars          *int                      `json:"stars,omitempty" yaml:"stars,omitempty"`
}

func ArrowListItemDTOFrom(
	a models.ArrowListDTO,
) ArrowListItemDTO {
	return ArrowListItemDTO{
		DTO:            extension.DTOFrom(a.Extending, a.Parent),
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
