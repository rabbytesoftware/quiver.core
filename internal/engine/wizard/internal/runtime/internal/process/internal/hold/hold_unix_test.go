//go:build darwin || linux

package hold

import (
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func isTaken(
	t *testing.T,
	path string,
) bool {
	t.Helper()
	asking, err := os.Open(path)
	require.NoError(t, err)
	defer func() { _ = asking.Close() }()
	return errors.Is(unix.Flock(int(asking.Fd()), unix.LOCK_EX|unix.LOCK_NB), unix.EWOULDBLOCK)
}

func TestStart_WhereSomebodyElseHoldsTheFileItIsPrintedAllTheSame(
	t *testing.T,
) {
	s := newStage(t)
	other, err := os.OpenFile(s.output, os.O_WRONLY|os.O_APPEND, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = other.Close() })
	require.NoError(t, unix.Flock(int(other.Fd()), unix.LOCK_EX))
	program := exec.Command("echo", "kept")

	awaitReleased, err := Start(t.Context(), program, s.output)

	require.NoError(t, err)
	awaitReleased()
	require.NoError(t, program.Wait())
	printed, err := os.ReadFile(s.output)
	require.NoError(t, err)
	require.Equal(t, "kept\n", string(printed))
}
