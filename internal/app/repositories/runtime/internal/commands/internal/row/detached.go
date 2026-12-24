package row

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func Detached(
	current *domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) domainRuntime.ArrowRuntime {
	next := *current
	next.State = domain.ArrowStateDetached
	next.Execution = nil
	next.Process = &process
	return next
}
