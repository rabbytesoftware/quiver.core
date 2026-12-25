package shelf

import (
	"errors"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/yielding"
)

var ErrNotAWorkdir = errors.New("shelf: not a namespace workdir")

var ErrNoApp = errors.New("shelf: no app to start was found for this arrow")

var ErrNameTaken = yielding.ErrTaken
