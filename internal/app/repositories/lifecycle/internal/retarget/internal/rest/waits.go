package rest

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Waits interface {
	AwaitClosing(
		ctx context.Context,
		jobID string,
		app domain.Namespace,
	) error
	EndWait(
		ctx context.Context,
		jobID string,
	) error
}
