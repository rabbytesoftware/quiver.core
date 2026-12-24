package models

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Detection struct {
	Namespace domain.Namespace
	PID       int
	StartedAt time.Time
}
