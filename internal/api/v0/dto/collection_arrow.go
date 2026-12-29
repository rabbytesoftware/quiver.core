package dto

import (
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type CollectionArrowDTO struct {
	extension.DTO `yaml:",inline"`

	Namespace   string            `json:"namespace" yaml:"namespace"`
	Resolved    bool              `json:"resolved" yaml:"resolved"`
	Name        string            `json:"name,omitempty" yaml:"name,omitempty"`
	Description string            `json:"description,omitempty" yaml:"description,omitempty"`
	Media       domain.ArrowMedia `json:"media" yaml:"media"`

	Origin         string `json:"origin,omitempty" yaml:"origin,omitempty"`
	Confidence     string `json:"confidence,omitempty" yaml:"confidence,omitempty"`
	HostConfidence string `json:"host_confidence,omitempty" yaml:"host_confidence,omitempty"`
}

func quiverArrowDTOFrom(
	a models.CollectionArrowDTO,
) CollectionArrowDTO {
	return CollectionArrowDTO{
		DTO:         extension.DTOFrom(a.Extending, ""),
		Namespace:   string(a.Namespace),
		Resolved:    a.Resolved,
		Name:        a.Name,
		Description: a.Description,
		Media:       a.Media,

		Origin:         a.Origin,
		Confidence:     a.Confidence,
		HostConfidence: a.HostConfidence,
	}
}
