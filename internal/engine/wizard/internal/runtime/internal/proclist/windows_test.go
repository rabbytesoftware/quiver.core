//go:build windows

package proclist

import (
	"math"
	"os"
	"os/exec"
	"slices"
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

func TestBeganAt_OneWeMayNotWaitFor_IsKnownToo(
	t *testing.T,
) {
	rows, err := table()
	require.NoError(t, err)
	at := slices.IndexFunc(rows, func(
		row windows.ProcessEntry32,
	) bool {
		_, openErr := open(int(row.ProcessID))
		_, askErr := openWith(windows.PROCESS_QUERY_LIMITED_INFORMATION, int(row.ProcessID))
		return openErr != nil && askErr == nil
	})
	if at < 0 {
		t.Skip("this user may wait for everybody who runs")
	}

	began, err := newSystem().BeganAt(int(rows[at].ProcessID))

	require.NoError(t, err)
	assert.False(t, began.IsZero())
}

func askedAfterItsEnd(
	t *testing.T,
	code string,
) error {
	t.Helper()
	child := exec.CommandContext(t.Context(), "cmd.exe", "/C", "exit "+code)
	require.NoError(t, child.Start())
	held, err := open(child.Process.Pid)
	require.NoError(t, err)
	defer func() { _ = windows.CloseHandle(held) }()
	_ = child.Wait()
	_, err = newSystem().BeganAt(child.Process.Pid)
	return err
}

func TestBeganAt_EndedButStillHeld_IsNotRunning(
	t *testing.T,
) {
	for _, code := range []string{"0", "3", "259"} {
		t.Run(code, func(
			t *testing.T,
		) {
			assert.ErrorIs(t, askedAfterItsEnd(t, code), ErrNotRunning)
		})
	}
}
