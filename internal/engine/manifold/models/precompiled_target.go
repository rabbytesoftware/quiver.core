package models

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type PrecompiledTarget struct {
	Base         string                               `yaml:"base"         json:"base"`
	Requirements domain.Requirement                   `yaml:"requirements" json:"requirements"`
	Tools        []domain.Namespace                   `yaml:"tools"        json:"tools"`
	Services     []domain.Namespace                   `yaml:"services"     json:"services"`
	Exports      map[string]step.Overrideable[string] `yaml:"exports"      json:"exports"`
	Lifecycle    domain.TargetLifecycle               `yaml:"lifecycle"    json:"lifecycle"`
	Methods      map[string]domain.Method             `yaml:"methods"      json:"methods"`
	MethodOrder  []string                             `yaml:"method_order" json:"method_order"`
	Expose       domain.Expose                        `yaml:"expose"       json:"expose"`
}
