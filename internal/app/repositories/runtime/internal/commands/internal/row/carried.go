package row

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

func Carried(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	if current == nil {
		return domainRuntime.ArrowRuntime{}
	}
	return *current
}
