package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type ArrowListDTO struct {
	Extension

	Namespace      domain.Namespace      `json:"namespace"`
	Name           string                `json:"name"`
	Description    string                `json:"description"`
	Tags           []string              `json:"tags"`
	Media          domain.ArrowMedia     `json:"media"`
	Versions       []InstalledVersionDTO `json:"versions"`
	Origin         string                `json:"origin"`
	Confidence     string                `json:"confidence,omitempty"`
	HostConfidence string                `json:"host_confidence,omitempty"`
	CompatibleOS   []domain.OS           `json:"compatible_os"`
	Stars          *int                  `json:"stars,omitempty"`
	Startable      bool                  `json:"startable"`
	Parent         domain.Namespace      `json:"parent,omitempty"`
}
