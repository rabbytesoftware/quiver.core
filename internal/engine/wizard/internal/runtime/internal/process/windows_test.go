//go:build windows

package process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func runShellWrapped(
	t *testing.T,
	command string,
) (string, int) {
	t.Helper()

	return printedBy(t, shell(command))
}

func TestWindowsProcess_ShellWrap_QuotedPathWithSpacesIsFound(
	t *testing.T,
) {
	dir := filepath.Join(t.TempDir(), "Program Files", "Quiver")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	installed := filepath.Join(dir, "quiverdesktop.exe")
	if err := os.WriteFile(installed, []byte("stub"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	testCases := []struct {
		name     string
		path     string
		wantExit int
	}{
		{name: "installed", path: installed, wantExit: 0},
		{name: "not installed", path: filepath.Join(dir, "missing.exe"), wantExit: 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			command := `if exist "` + tc.path + `" (exit 0) else (exit 1)`

			_, got := runShellWrapped(t, command)

			require.Equal(t, tc.wantExit, got)
		})
	}
}

func TestWindowsProcess_ShellWrap_LeadingQuotedCommandIsFound(
	t *testing.T,
) {
	systemCmd := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	data, err := os.ReadFile(systemCmd)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", systemCmd, err)
	}

	dir := filepath.Join(t.TempDir(), "Program Files", "Quiver")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	nested := filepath.Join(dir, "nested.exe")
	if err := os.WriteFile(nested, data, 0o755); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	command := `"` + nested + `" /C echo found-the-nested-invocation`
	got, exit := runShellWrapped(t, command)

	if exit != 0 {
		t.Errorf("ExitCode = %d, want 0 for %s", exit, command)
	}
	if !strings.Contains(got, "found-the-nested-invocation") {
		t.Errorf("Output = %q, want it to contain %q", got, "found-the-nested-invocation")
	}
}

func TestWindowsProcess_ShellWrap_UnquotedCommandsStillRun(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		command  string
		wantOut  string
		wantExit int
	}{
		{name: "simple echo", command: "echo hello", wantOut: "hello", wantExit: 0},
		{name: "chained commands", command: "echo one && echo two", wantOut: "two", wantExit: 0},
		{name: "bare word", command: "ver", wantOut: "", wantExit: 0},
		{name: "unquoted path", command: `dir C:\Windows\System32\cmd.exe`, wantOut: "cmd.exe", wantExit: 0},
		{name: "non zero exit", command: "exit 3", wantOut: "", wantExit: 3},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			printed, got := runShellWrapped(t, tc.command)

			require.Equal(t, tc.wantExit, got)
			require.Contains(t, printed, tc.wantOut)
		})
	}
}

func TestAttributesOf_OnlyAWrappedCommandWritesItsOwnLine(
	t *testing.T,
) {
	config := models.NewConfig([]string{desktopProbe})
	require.Empty(t, attributesOf(config).CmdLine)

	config.ShellWrap = true
	require.Equal(t, windowsShellCommandLine([]string{desktopProbe}), attributesOf(config).CmdLine)
}

func TestAttributesOf_EveryStep_OpensNoConsoleWindow(
	t *testing.T,
) {
	config := models.NewConfig([]string{"app.exe"})
	attributes := attributesOf(config)

	require.NotZero(t, attributes.CreationFlags&windows.CREATE_NO_WINDOW)
	require.False(t, attributes.HideWindow, "it would hide the window of a program with one")
	require.NotSame(t, attributes, attributesOf(config))
}

// Pinned against the real escaper rather than a copy of it: this is the
// transformation the fix exists to avoid, and the backslashes it inserts are
// exactly what ends up inside the path cmd then fails to find.
func TestWindowsShellCommandLine_GoEscapingWouldMangleTheProbe(t *testing.T) {
	escaped := syscall.EscapeArg(desktopProbe)

	if !strings.Contains(escaped, `\"`) {
		t.Fatalf("syscall.EscapeArg(%s) = %s, expected it to backslash-escape the quotes", desktopProbe, escaped)
	}
	if got := windowsShellCommandLine([]string{desktopProbe}); strings.Contains(got, `\"`) {
		t.Errorf("windowsShellCommandLine() = %s, want the command's own quotes left alone", got)
	}
}

func TestNew_CannotBeHeld_IsEndedWithAllItStarted(
	t *testing.T,
) {
	list, config := proclist.New(), shell("ping -n 300 127.0.0.1")
	printed, output, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = printed.Close() }()
	var started domainRuntime.ProcessID
	withItsNameTaken := func(
		pid int,
	) (domainRuntime.ProcessID, error) {
		found, err := list.Identify(pid)
		started = found
		_, readErr := io.ReadFull(printed, make([]byte, 1))
		return found, errors.Join(err, readErr, takeNameOf(t, found))
	}

	_, err = printing(t.Context(), config, output, withItsNameTaken)
	require.NoError(t, output.Close())
	_, readErr := io.Copy(io.Discard, printed)

	require.ErrorContains(t, err, "process: hold")
	require.NoError(t, readErr)
	require.True(t, started.IsIdentified())
	require.False(t, list.IsRunning(started))
}

func takeNameOf(
	t *testing.T,
	first domainRuntime.ProcessID,
) error {
	t.Helper()
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Local\quiver-program-%d-%s`, first.PID, first.Birth))
	if err != nil {
		return err
	}
	event, err := windows.CreateEvent(nil, 1, 0, name)
	if err != nil {
		return err
	}
	t.Cleanup(func() { _ = windows.CloseHandle(event) })
	return nil
}

func TestKeepTogether_HoldsItAndPassesOverOneThatHasEnded(
	t *testing.T,
) {
	proc, err := start(t.Context(), longRunning())
	require.NoError(t, err)
	first := startedOf(proc)
	members, err := proclist.New().Family(first, nil)
	require.NoError(t, err)
	assert.Contains(t, members, first.ProcessID)
	require.NoError(t, proc.(*baseProcess).endFirst())

	require.NoError(t, awaitFirst(first.PID))
	release, err := keepTogether(first.ProcessID)

	require.NoError(t, err)
	release()
}
