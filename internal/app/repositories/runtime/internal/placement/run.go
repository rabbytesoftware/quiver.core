package placement

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Run struct {
	Namespace  domain.Namespace
	Method     string
	WorkDir    string
	Outcome    domainRuntime.ExecutionOutcome
	FoundNoApp bool
}
