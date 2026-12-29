package switching

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	deps.Arrow
	Folders
	Add(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type Folders interface {
	AdmitWorkDirMove(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	MoveWorkDir(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
}

type Runtime interface {
	bracket.Runtime
	deps.Runtime
}
