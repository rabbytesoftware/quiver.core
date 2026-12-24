package runtime

import (
	"errors"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

var (
	ErrUnsupportedOS  = errors.New("unsupported operating system")
	ErrInvalidSignal  = program.ErrInvalidSignal
	ErrNotRunning     = program.ErrNotRunning
	ErrStillRunning   = program.ErrStillRunning
	ErrEmptyCommand   = models.ErrEmptyCommand
	ErrInvalidTimeout = models.ErrInvalidTimeout
)
