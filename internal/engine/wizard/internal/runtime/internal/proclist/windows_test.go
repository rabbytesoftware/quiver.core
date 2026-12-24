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

func TestOpen_EndedButStillHeld_IsNotRunning(
	t *testing.T,
) {
	child := exec.CommandContext(t.Context(), os.Args[0])
	child.Env = append(os.Environ(), "QUIVER_PROCLIST_WAITER=1")
	stdin, err := child.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, child.Start())
	pid := uint32(child.Process.Pid)
	held, err := windows.OpenProcess(readable, false, pid)
	require.NoError(t, err)
	defer func() { _ = windows.CloseHandle(held) }()

	require.NoError(t, stdin.Close())
	require.NoError(t, child.Wait())
	_, err = open(pid)

	assert.ErrorIs(t, err, ErrNotRunning)
}

func TestAppendRunning_WhatCannotBeOpened_IsLeftOut(
	t *testing.T,
) {
	assert.Empty(t, appendRunning(nil, 0))
}

func TestStartedAt_NumberNoProcessCanHave_SaysSo(
	t *testing.T,
) {
	for _, pid := range []int{-1, 0, math.MaxUint32 + 1} {
		_, err := newSystem().StartedAt(pid)

		assert.ErrorIs(t, err, ErrNotRunning)
	}
}
