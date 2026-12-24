package printout

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Output interface {
	ReadOutput(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		lines int,
	) (models.Output, error)
	FollowOutput(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		lines int,
	) (models.OutputFeed, error)
	RenameOutput(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
}
