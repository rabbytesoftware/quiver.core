package process

import (
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Identify func(
	pid int,
) (domainRuntime.ProcessID, error)
