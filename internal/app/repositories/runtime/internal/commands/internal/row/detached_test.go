package row

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestDetached_KeepsTheNumberAndForgetsTheRun(
	t *testing.T,
) {
	process := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 7}}}
	side := &domainRuntime.Execution{ID: "side"}
	current := domainRuntime.ArrowRuntime{Ref: "a/b/c@v1", State: domain.ArrowStateStopping, Execution: &domainRuntime.Execution{ID: "stop"}, SideRun: side}

	got := Detached(&current, process)

	assert.Equal(t, domainRuntime.ArrowRuntime{Ref: "a/b/c@v1", State: domain.ArrowStateDetached, Process: &process, SideRun: side}, got)
}
