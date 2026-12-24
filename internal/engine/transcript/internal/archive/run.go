package archive

import "github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"

type Run struct {
	recording.Recording
	ID string
}
