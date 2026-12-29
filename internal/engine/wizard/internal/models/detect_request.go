package models

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type DetectRequest struct {
	Namespace domain.Namespace
	WorkDir   string
	Desktop   []domain.ExposeEntry
}
