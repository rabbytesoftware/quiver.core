//go:build windows

package proclist

import (
	"math"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestIsRunning_EndedButStillHeld_IsNotRunning(
	t *testing.T,
) {
	child := exec.CommandContext(t.Context(), os.Args[0])
	child.Env = append(os.Environ(), "QUIVER_PROCLIST_WAITER=1")
	stdin, err := child.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, child.Start())
	list := newSystem()
	process, err := list.Identify(child.Process.Pid)
	require.NoError(t, err)
	held, err := open(process.PID)
	require.NoError(t, err)
	defer func() { _ = windows.CloseHandle(held) }()

	require.NoError(t, stdin.Close())
	require.NoError(t, child.Wait())

	assert.False(t, list.IsRunning(process))
	same, err := list.Identify(process.PID)
	require.NoError(t, err)
	assert.Equal(t, process, same)
}

func TestAppendRunning_WhatCannotBeOpened_IsLeftOut(
	t *testing.T,
) {
	assert.Empty(t, appendRunning(nil, windows.ProcessEntry32{}, nil))
}

func TestIdentify_NumberNoProcessCanHave_SaysSo(
	t *testing.T,
) {
	_, err := newSystem().Identify(math.MaxUint32 + 1)

	assert.ErrorIs(t, err, ErrNotRunning)
}
