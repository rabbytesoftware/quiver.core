package step

import (
	"context"
	"os"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

type Request struct {
	NSKey   string
	WorkDir string
	Vars    map[string]string
	OSArch  domain.OS
	Holding string
	Target  models.Target
	Output  *os.File
	Own     []string
	Placed  func(
		ctx context.Context,
	) []string
	Patience time.Duration
	Emit     func(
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
