//go:build !windows

package launch

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStart_FallsBackToTheNextAttemptWhenOneIsRefused(
	t *testing.T,
) {
	refused := &syscall.SysProcAttr{Chroot: "/nonexistent-dir-for-test"}

	started, err := Start(os.Args[0], []string{"-test.run=^$"}, os.Environ(), []*syscall.SysProcAttr{refused, {Setsid: true}})

	require.NoError(t, err)
	assert.Positive(t, started.PID())
	started.End(time.Minute)
}

func TestStart_EveryAttemptRefusedReportsThem(
	t *testing.T,
) {
	refused := &syscall.SysProcAttr{Chroot: "/nonexistent-dir-for-test"}

	_, err := Start(os.Args[0], nil, nil, []*syscall.SysProcAttr{refused, refused})

	require.Error(t, err)
}
