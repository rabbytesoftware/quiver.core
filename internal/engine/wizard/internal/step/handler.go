package step

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type Request struct {
	NSKey   string
	WorkDir string
	Vars    map[string]string
	OSArch  domain.OS
	Program runtime.Program

	OutputPath string
	Emit       func(models.Event)
}

type Handler[S any] interface {
	Execute(
		ctx context.Context,
		req Request,
		s S,
	) error
}
