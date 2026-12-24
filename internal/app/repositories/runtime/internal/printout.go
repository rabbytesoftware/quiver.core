package runtimeinternal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
	NoteWriters(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		executionID string,
		writers []domainRuntime.ProcessID,
	)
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
