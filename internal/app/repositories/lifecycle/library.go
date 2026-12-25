package lifecycle

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/cleanup"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/dropping"
)

type Library interface {
	cleanup.Library
	dropping.Marker
}
