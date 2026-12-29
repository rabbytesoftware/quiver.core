package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type CollectionListDTO struct {
	Namespace   domain.Namespace `json:"namespace"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Tags        []string         `json:"tags"`
	ArrowCount  int              `json:"arrow_count"`
	Followed    bool             `json:"followed"`
}

type CollectionDetailDTO struct {
	Namespace   domain.Namespace       `json:"namespace"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	URL         string                 `json:"url"`
	Maintainers []string               `json:"maintainers"`
	Tags        []string               `json:"tags"`
	Media       domain.CollectionMedia `json:"media"`
	Arrows      []CollectionArrowDTO   `json:"arrows"`
	Followed    bool                   `json:"followed"`
}

type CollectionArrowDTO struct {
	domain.Extending
	Namespace   domain.Namespace  `json:"namespace"`
	Resolved    bool              `json:"resolved"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Media       domain.ArrowMedia `json:"media"`

	Origin         string `json:"origin,omitempty"`
	Confidence     string `json:"confidence,omitempty"`
	HostConfidence string `json:"host_confidence,omitempty"`
}
