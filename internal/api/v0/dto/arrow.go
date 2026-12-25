package dto

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/hub"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ArrowDTO struct {
	Namespace     string            `json:"namespace" yaml:"namespace"`
	Name          string            `json:"name" yaml:"name"`
	Description   string            `json:"description" yaml:"description"`
	Tags          []string          `json:"tags" yaml:"tags"`
	Media         domain.ArrowMedia `json:"media" yaml:"media"`
	UserInstalled bool              `json:"user_installed" yaml:"user_installed"`
	LastUsedAt    string            `json:"last_used_at,omitempty" yaml:"last_used_at,omitempty"`
	Origin        string            `json:"origin" yaml:"origin"`
	Inference     *InferenceDTO     `json:"inference,omitempty" yaml:"inference,omitempty"`
	Stars         *int              `json:"stars,omitempty" yaml:"stars,omitempty"`
}

func ArrowDTOFrom(
	a domain.Arrow,
) ArrowDTO {
	return ArrowDTO{
		Namespace:     string(a.Namespace),
		Name:          a.Name,
		Description:   a.Description,
		Tags:          a.Tags,
		Media:         a.Media,
		UserInstalled: a.UserInstalled,
		LastUsedAt:    timestampOf(a.LastUsedAt),
		Origin:        a.Origin(),
		Inference:     InferenceDTOFrom(a.Generator),
		Stars:         a.Stars,
	}
}

type ArrowEventDTO struct {
	Event string `json:"event" yaml:"event"`
	ArrowDTO
	Startable *bool  `json:"startable,omitempty" yaml:"startable,omitempty"`
	Replaces  string `json:"replaces,omitempty" yaml:"replaces,omitempty"`
}

func ArrowEventDTOFrom(
	evt hub.ArrowEvent,
) ArrowEventDTO {
	if evt.Kind == hub.CatalogRemoved {
		return ArrowEventDTO{
			Event:    "removed",
			ArrowDTO: ArrowDTO{Namespace: string(evt.Namespace)},
		}
	}
	return ArrowEventDTO{
		Event:     "upserted",
		ArrowDTO:  ArrowDTOFrom(evt.Arrow),
		Startable: new(evt.Startable(domain.CurrentOS())),
		Replaces:  evt.Replaces.String(),
	}
}

func timestampOf(
	at time.Time,
) string {
	if at.IsZero() {
		return ""
	}
	return at.Format(time.RFC3339)
}
