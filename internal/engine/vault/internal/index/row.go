package index

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Row struct {
	Namespace domain.Namespace
	Ref       string
	Meta      Meta
	SeenAt    time.Time
}
