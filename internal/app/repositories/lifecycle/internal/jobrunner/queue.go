package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Queue interface {
	Queue(
		ctx context.Context,
	) (downloadjob.Queue, error)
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
	RecordSteps(
		ctx context.Context,
		id string,
	) error
	Finish(
		ctx context.Context,
		id string,
		ending downloadjob.Ending,
	) error
	Report(
		ctx context.Context,
		id string,
		progress downloadjob.Progress,
	)
}
