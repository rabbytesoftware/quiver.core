package lifecycle

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/extension"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
)

type Graph interface {
	bracket.Graph
	deps.Graph
	extension.Graph
	service.Graph
}
