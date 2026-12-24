package runtimeinternal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
)

type Printout interface {
	Open(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	) transcript.Sheet
	LastLines(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
		within transcript.Part,
	) string
	Close(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	)
	Resume(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
	)
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	)
}
