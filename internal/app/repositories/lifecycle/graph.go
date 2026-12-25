package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/rowremoval"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Graph interface {
	bracket.Graph
	deps.Graph
	service.Graph
	keeping.Table
	keeping.Kinship
	admission.Links
	rowremoval.Links

	RenameLinked(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
}
