package runtime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestPorts_AreThoseOfTheRun(
	t *testing.T,
) {
	run := runtime.Execution{Ports: []string{"GAME", "QUERY"}}

	assert.Empty(t, runtime.ArrowRuntime{}.Ports())
	assert.Equal(t, []string{"GAME", "QUERY"}, runtime.ArrowRuntime{Execution: &run}.Ports())
}

func TestNeedsDependencies_WhileASyncIsPending(
	t *testing.T,
) {
	assert.False(t, (&runtime.ArrowRuntime{}).NeedsDependencies())
	assert.True(t, (&runtime.ArrowRuntime{PendingDepSync: &runtime.DepSyncInfo{}}).NeedsDependencies())
}
