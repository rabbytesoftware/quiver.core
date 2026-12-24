package step

import (
	"context"
	"os"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

type Request struct {
	NSKey   string
	WorkDir string
	Vars    map[string]string
	OSArch  domain.OS
	Target  models.Target
	Output  *os.File
	Holding string
	Own     []string
	Placed  func(
		ctx context.Context,
	) []string
	Patience time.Duration
	Record   func(
		ctx context.Context,
		process domainRuntime.Process,
	) error
	Emit func(
		models.Event,
	)
}

type Handler[S any] interface {
	Execute(
		ctx context.Context,
		req Request,
		s S,
	) error
}
