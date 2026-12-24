package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/conclusion"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Queue interface {
	conclusion.Queue

	Advance(
		ctx context.Context,
		id string,
		stage downloadjob.Stage,
	) error
	Replan(
		ctx context.Context,
		id string,
		target domain.Available,
		retired []domain.Namespace,
	) error
	Report(
		ctx context.Context,
		id string,
		progress downloadjob.Progress,
	)
}
