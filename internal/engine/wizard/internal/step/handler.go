package step

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

type Request struct {
	NSKey   string
	WorkDir string
	Vars    map[string]string
	OSArch  domain.OS
	PID     int
	Emit    func(models.Event)
	Holding string
}

type Handler[S any] interface {
	Execute(
		ctx context.Context,
		req Request,
		s S,
	) error
}
