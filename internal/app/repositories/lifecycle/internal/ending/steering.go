package ending

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type Steering interface {
	TakeEnd(
		run domainRuntime.ArrowRuntime,
	) (isOwn bool)
}
