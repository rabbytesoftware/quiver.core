package runtimeinternal

import (
	"context"
	"os"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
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

type processes interface {
	ProcessAlive(
		pid int,
	) bool
	IsSameProcess(
		pid int,
		startedAt time.Time,
	) bool
	EndProcess(
		ctx context.Context,
		pid int,
	) error
}

type attacher interface {
	Attach(
		ctx context.Context,
		pid int,
		startedAt time.Time,
	) wizardPkg.Execution
}
