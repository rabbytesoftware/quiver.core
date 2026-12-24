package assembler

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type assembleOptions struct {
	targetRef string
	recorded  *domainRuntime.Execution
}
