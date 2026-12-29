package extension

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type DTO struct {
	Extends       string    `json:"extends,omitempty" yaml:"extends,omitempty"`
	ExtensionType string    `json:"extension_type,omitempty" yaml:"extension_type,omitempty"`
	Accepts       []TypeDTO `json:"accepts,omitempty" yaml:"accepts,omitempty"`
	Parent        string    `json:"parent,omitempty" yaml:"parent,omitempty"`
}

type TypeDTO struct {
	Key    string `json:"key" yaml:"key"`
	Label  string `json:"label" yaml:"label"`
	Plural string `json:"plural" yaml:"plural"`
}

func DTOFrom(
	extending domain.Extending,
	parent domain.Namespace,
) DTO {
	dto := DTO{Parent: parent.String()}
	if extending.Extends != nil {
		dto.Extends, dto.ExtensionType = extending.Extends.Arrow.String(), extending.Extends.Type
	}
	for _, accepted := range extending.Extensions {
		dto.Accepts = append(dto.Accepts, TypeDTO{Key: accepted.Key, Label: accepted.Label, Plural: accepted.Plural})
	}
	return dto
}
