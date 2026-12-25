package side

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func requireCurrent(
	op string,
	current *domainRuntime.ArrowRuntime,
	executionID string,
) error {
	if current == nil || current.SideRun == nil || current.SideRun.ID != executionID {
		return row.Superseded(op)
	}
	return nil
}
