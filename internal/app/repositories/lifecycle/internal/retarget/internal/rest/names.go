package rest

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Names interface {
	Take(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Lend(
		job downloadjob.Job,
	)
}
