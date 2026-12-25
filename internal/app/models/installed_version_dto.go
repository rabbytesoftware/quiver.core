package models

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type InstalledVersionDTO struct {
	Ref         string            `json:"ref"`
	ResolvedRef string            `json:"resolved_ref"`
	State       domain.ArrowState `json:"state"`
	InstalledAt time.Time         `json:"installed_at"`
	LastUsedAt  time.Time         `json:"last_used_at"`
	Startable   bool              `json:"startable"`
}
