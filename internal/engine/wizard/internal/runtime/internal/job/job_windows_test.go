//go:build windows

package job

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func waiting(
	t *testing.T,
) (process domainRuntime.ProcessID, end func()) {
	t.Helper()
	cmd := exec.Command("cmd.exe", "/C", "set /p held=")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	end = func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}
	t.Cleanup(end)
	return domainRuntime.ProcessID{PID: cmd.Process.Pid, Birth: t.Name()}, end
}

func opened(
	t *testing.T,
	process domainRuntime.ProcessID,
) *Job {
	t.Helper()
	j, err := Open(process)
	require.NoError(t, err)
	t.Cleanup(j.Close)
	return j
}

func TestTake_WhoOpensTheJobAgainFindsTheProgram(
	t *testing.T,
) {
	process, end := waiting(t)
	require.NoError(t, opened(t, process).Take(process.PID))
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(process.PID))
	require.NoError(t, err)
	t.Cleanup(func() { _ = windows.CloseHandle(handle) })

	again := opened(t, process)

	members, err := again.Members()
	require.NoError(t, err)
	assert.Contains(t, members, process.PID)
	assert.True(t, again.Has(handle))
	end()
	members, err = again.Members()
	require.NoError(t, err)
	assert.NotContains(t, members, process.PID)
}

func TestOpen_TheSameNumberBornAtAnotherTime_IsAnotherJob(
	t *testing.T,
) {
	process, _ := waiting(t)
	require.NoError(t, opened(t, process).Take(process.PID))
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(process.PID))
	require.NoError(t, err)
	t.Cleanup(func() { _ = windows.CloseHandle(handle) })

	other := opened(t, domainRuntime.ProcessID{PID: process.PID, Birth: "another"})

	members, err := other.Members()
	require.NoError(t, err)
	assert.Empty(t, members)
	assert.False(t, other.Has(handle))
}

func TestOpen_NameIsImpossible_Fails(
	t *testing.T,
) {
	_, err := Open(domainRuntime.ProcessID{PID: 1, Birth: "\x00"})

	assert.ErrorContains(t, err, "job: name of 1")
}

func TestTake_NobodyHasTheNumber_Fails(
	t *testing.T,
) {
	assert.ErrorContains(t, opened(t, domainRuntime.ProcessID{Birth: t.Name()}).Take(0), "job: open 0")
}

func TestEndingWithUs_OnlyWhoMayOutliveItGoesOn(
	t *testing.T,
) {
	ending, err := EndingWithUs()
	require.NoError(t, err)
	keeping, err := EndingWithUs()
	require.NoError(t, err)
	gone, kept := memberOf(t, ending), memberOf(t, keeping)

	require.NoError(t, keeping.LetOutlive())
	keeping.Close()
	ending.Close()

	_, err = windows.WaitForSingleObject(gone, windows.INFINITE)
	require.NoError(t, err)
	state, err := windows.WaitForSingleObject(kept, 0)
	require.NoError(t, err)
	assert.Equal(t, uint32(windows.WAIT_TIMEOUT), state)
}

func memberOf(
	t *testing.T,
	j *Job,
) windows.Handle {
	t.Helper()
	process, _ := waiting(t)
	handle, err := windows.OpenProcess(takeable|windows.SYNCHRONIZE, false, uint32(process.PID))
	require.NoError(t, err)
	t.Cleanup(func() { _ = windows.CloseHandle(handle) })
	require.NoError(t, windows.AssignProcessToJobObject(j.Handle(), handle))
	return handle
}
