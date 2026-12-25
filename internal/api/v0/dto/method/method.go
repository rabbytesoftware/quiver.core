package method

import (
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	kindLifecycle = "lifecycle"
	kindCustom    = "custom"
)

type DTO struct {
	Name        string     `json:"name" yaml:"name"`
	Kind        string     `json:"kind" yaml:"kind" enums:"lifecycle,custom"`
	AvailableIn []string   `json:"available_in,omitempty" yaml:"available_in,omitempty"`
	Consent     ConsentDTO `json:"consent" yaml:"consent"`
}

func DTOsFrom(
	entries []domain.MethodEntry,
) []DTO {
	methods := make([]DTO, len(entries))
	for i, entry := range entries {
		methods[i] = dtoFrom(entry)
	}
	return methods
}

func dtoFrom(
	entry domain.MethodEntry,
) DTO {
	name, kind := namedToClients(entry.Name)
	return DTO{
		Name:        name,
		Kind:        kind,
		AvailableIn: availableIn(entry.AvailableIn),
		Consent:     consentFrom(entry.Consent),
	}
}

func namedToClients(
	method string,
) (name, kind string) {
	switch method {
	case domain.MethodInstall, domain.MethodUpdate, domain.MethodExecute, domain.MethodStop, domain.MethodUninstall:
		return strings.TrimPrefix(method, "_"), kindLifecycle
	default:
		return method, kindCustom
	}
}

func availableIn(
	states []domain.ArrowState,
) (names []string) {
	for _, state := range states {
		names = append(names, string(state))
	}
	return names
}
