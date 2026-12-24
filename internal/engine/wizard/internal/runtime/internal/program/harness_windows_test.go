//go:build windows

package program_test

import (
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/job"
)

func ofItsOwn() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{}
}

func hold(
	t *testing.T,
	process domainRuntime.ProcessID,
) {
	t.Helper()
	held, err := job.Open(process)
	require.NoError(t, err)
	t.Cleanup(held.Close)
	require.NoError(t, held.Take(process.PID))
}
