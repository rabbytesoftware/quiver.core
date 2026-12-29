package remnant

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type Processes interface {
	Living(
		process domainRuntime.Process,
	) *domainRuntime.Process
}
