//go:build windows

package tree

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

const goneWithin = 10 * time.Second

func startNestedShells(
	t *testing.T,
) (*exec.Cmd, *bufio.Reader) {
	t.Helper()
	shells := exec.Command("cmd", "/C", "cmd /C echo ready & cmd /C ping -n 120 127.0.0.1")
	printed, err := shells.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, shells.Start())
	output := bufio.NewReader(printed)
	_, err = output.ReadString('\n')
	require.NoError(t, err)
	return shells, output
}

func TestKill_EndsTheProgramAndAllItStarted(
	t *testing.T,
) {
	shells, output := startNestedShells(t)
	_, err := output.ReadString(':')
	require.NoError(t, err)
	allGone := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, output)
		allGone <- err
	}()

	require.NoError(t, Kill(shells.Process.Pid))

	select {
	case err := <-allGone:
		require.NoError(t, err)
	case <-time.After(goneWithin):
		require.Fail(t, "a program of the tree still holds its output")
	}
	assert.Error(t, shells.Wait())
}

func TestKill_AProgramThatIsGone_IsAnError(
	t *testing.T,
) {
	const pidOfNobody = 0x7FFFFFFC

	assert.Error(t, Kill(pidOfNobody))
}

func TestChildren_AreThoseTheProgramStarted(
	t *testing.T,
) {
	shells, _ := startNestedShells(t)
	t.Cleanup(func() {
		_ = Kill(shells.Process.Pid)
		_ = shells.Wait()
	})
	own, err := open(uint32(os.Getpid()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = windows.CloseHandle(own.handle) })

	children, err := own.children()

	require.NoError(t, err)
	pids := make([]uint32, 0, len(children))
	for _, child := range children {
		pids = append(pids, child.pid)
		require.NoError(t, windows.CloseHandle(child.handle))
	}
	assert.Contains(t, pids, uint32(shells.Process.Pid))
}

func TestIsParentOf_AProgramFromAnotherTime_IsNot(
	t *testing.T,
) {
	const startedAt, listedAt = 10, 20
	testCases := []struct {
		name  string
		child int64
		want  bool
	}{
		{name: "started before it", child: 9},
		{name: "started with it", child: 10, want: true},
		{name: "started after it", child: 15, want: true},
		{name: "started after the list was made", child: 21},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := program{startedAt: startedAt}.isParentOf(program{startedAt: tc.child}, listedAt)

			assert.Equal(t, tc.want, got)
		})
	}
}
