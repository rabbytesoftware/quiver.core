//go:build darwin || linux

package hold

import (
	"context"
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

func TestStart_AFileSomebodyElseHoldsIsNotUsed(
	t *testing.T,
) {
	s := newStage(t)
	other, err := open(s.output)
	require.NoError(t, err)
	t.Cleanup(func() { _ = other.Close() })

	awaitReleased, err := Start(context.Background(), exec.Command("echo", "lost"), s.output)

	require.NoError(t, err)
	awaitReleased()
	printed, err := os.ReadFile(s.output)
	require.NoError(t, err)
	require.Empty(t, printed)
}
