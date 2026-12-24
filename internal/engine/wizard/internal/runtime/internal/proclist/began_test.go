package proclist_test

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const rounding = 2 * time.Second

func TestBeganAt_IsTheTimeOfTheClock(
	t *testing.T,
) {
	list, before := proclist.New(), time.Now()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Wait() })
	self, err := list.Identify(os.Getpid())
	require.NoError(t, err)
	entries := list.Describe([]domainRuntime.ProcessID{self})
	require.Len(t, entries, 1)

	began, err := proclist.BeganAt(entries[0])

	require.NoError(t, err)
	assert.WithinRange(t, began, before.Add(-time.Hour), before.Add(rounding))
}
