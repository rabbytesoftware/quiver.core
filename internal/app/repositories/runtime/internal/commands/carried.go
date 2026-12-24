package commands

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

func carried(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	if current == nil {
		return domainRuntime.ArrowRuntime{}
	}
	return *current
}
