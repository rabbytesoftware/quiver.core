package proclist

import (
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Entry struct {
	domainRuntime.ProcessID
	StartedAt time.Time
	Path      string
}
