package extension

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type AcceptedTypeDTO struct {
	Key    string `json:"key" yaml:"key"`
	Label  string `json:"label" yaml:"label"`
	Plural string `json:"plural" yaml:"plural"`
}

func AcceptedTypeDTOsFrom(
	types []domain.ExtensionType,
) (accepted []AcceptedTypeDTO) {
	for _, t := range types {
		accepted = append(accepted, AcceptedTypeDTO{Key: t.Key, Label: t.Label, Plural: t.Plural})
	}
	return accepted
}
