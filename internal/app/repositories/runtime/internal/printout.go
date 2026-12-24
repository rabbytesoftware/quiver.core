package runtimeinternal

import (
	"context"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Printout interface {
	Open(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	) *os.File
	LastLines(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	) string
	Close(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	)
}
