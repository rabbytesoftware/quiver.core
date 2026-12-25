package dto

import (
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type CollectionArrowDTO struct {
	Namespace     string                      `json:"namespace" yaml:"namespace"`
	Resolved      bool                        `json:"resolved" yaml:"resolved"`
	Name          string                      `json:"name,omitempty" yaml:"name,omitempty"`
	Description   string                      `json:"description,omitempty" yaml:"description,omitempty"`
	Media         domain.ArrowMedia           `json:"media" yaml:"media"`
	Extends       string                      `json:"extends,omitempty" yaml:"extends,omitempty"`
	ExtensionType string                      `json:"extension_type,omitempty" yaml:"extension_type,omitempty"`
	Accepts       []extension.AcceptedTypeDTO `json:"accepts,omitempty" yaml:"accepts,omitempty"`
}

func quiverArrowDTOFrom(
	a models.CollectionArrowDTO,
) CollectionArrowDTO {
	return CollectionArrowDTO{
		Namespace:     string(a.Namespace),
		Resolved:      a.Resolved,
		Name:          a.Name,
		Description:   a.Description,
		Media:         a.Media,
		Extends:       a.Extends.String(),
		ExtensionType: a.ExtensionType,
		Accepts:       extension.AcceptedTypeDTOsFrom(a.Accepts),
	}
}
