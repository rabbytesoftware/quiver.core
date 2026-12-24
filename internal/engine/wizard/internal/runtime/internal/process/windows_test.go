//go:build windows

package process

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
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

// The wiring, not just the string: a shell-wrapped step must carry CmdLine, or
// syscall.StartProcess falls back to makeCmdLine and escapes the command again.
func TestWindowsProcess_ShellWrap_SetsCmdLine(t *testing.T) {
	config := models.NewConfig([]string{desktopProbe})
	config.ShellWrap = true

	proc, err := newProcess(context.Background(), config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := proc.Wait(ctx); err != nil {
		t.Fatalf("Wait() error = %v", err)
	}

	wp, ok := proc.(*windowsProcess)
	if !ok {
		t.Fatalf("newProcess() returned %T, want *windowsProcess", proc)
	}
	if wp.cmd.SysProcAttr == nil {
		t.Fatal("SysProcAttr is nil, so go's own escaping built the command line")
	}
	if got, want := wp.cmd.SysProcAttr.CmdLine, windowsShellCommandLine([]string{desktopProbe}); got != want {
		t.Errorf("CmdLine =\n\t%s\nwant\n\t%s", got, want)
	}
}

// A step that is not shell-wrapped runs an executable directly, where go's
// escaping is the correct escaping. Nothing may override it there.
func TestWindowsProcess_WithoutShellWrap_LeavesCmdLineEmpty(t *testing.T) {
	config := models.NewConfig([]string{"cmd.exe", "/C", "exit 0"})

	proc, err := newProcess(context.Background(), config)
	if err != nil {
		t.Fatalf("newProcess() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := proc.Wait(ctx); err != nil {
		t.Fatalf("Wait() error = %v", err)
	}

	wp, ok := proc.(*windowsProcess)
	if !ok {
		t.Fatalf("newProcess() returned %T, want *windowsProcess", proc)
	}
	if wp.cmd.SysProcAttr != nil && wp.cmd.SysProcAttr.CmdLine != "" {
		t.Errorf("CmdLine = %s, want empty so go escapes the arguments", wp.cmd.SysProcAttr.CmdLine)
	}
	if got := proc.ExitCode(); got != 0 {
		t.Errorf("ExitCode = %d, want 0", got)
	}
}

// A step's shell must not get a console window of its own: with a daemon that
// has no console (started detached, as self-update starts one) Windows gives
// every console child a new, visible one.
func TestWindowsProcess_StepsAreCreatedWithoutAConsoleWindow(t *testing.T) {
	testCases := []struct {
		name      string
		shellWrap bool
		command   []string
	}{
		{name: "shell wrapped", shellWrap: true, command: []string{"exit 0"}},
		{name: "direct", command: []string{"cmd.exe", "/C", "exit 0"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := models.NewConfig(tc.command)
			config.ShellWrap = tc.shellWrap

			proc, err := newProcess(context.Background(), config)
			if err != nil {
				t.Fatalf("newProcess() error = %v", err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := proc.Wait(ctx); err != nil {
				t.Fatalf("Wait() error = %v", err)
			}

			attrs := proc.(*windowsProcess).cmd.SysProcAttr
			if attrs == nil || attrs.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
				t.Errorf("SysProcAttr = %+v, want CREATE_NO_WINDOW set", attrs)
			}
			if attrs != nil && attrs.HideWindow {
				t.Error("HideWindow is set, which would hide the window of a GUI program a step starts")
			}
		})
	}
}

func TestNoWindowAttrs_AreNeverShared(t *testing.T) {
	if noWindowAttrs() == noWindowAttrs() {
		t.Fatal("two calls returned the same *SysProcAttr, so one step could change another's")
	}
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

func startTree(
	t *testing.T,
) (Process, io.Reader) {
	t.Helper()
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })

	config := shell("ping -n 120 127.0.0.1")
	config.Output = writer
	proc, err := newProcess(t.Context(), config)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	_, err = reader.Read(make([]byte, 1))
	require.NoError(t, err)
	return proc, reader
}

func TestWindowsProcess_EveryWayToEndIt_ReachesTheChildToo(
	t *testing.T,
) {
	testCases := []struct {
		name string
		end  func(Process) error
	}{
		{"stop", func(
			proc Process,
		) error {
			return proc.Stop(context.Background())
		}},
		{"end", func(
			proc Process,
		) error {
			return End(context.Background(), proc.PID(), time.Minute, time.Tick(time.Millisecond))
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			proc, reader := startTree(t)

			require.NoError(t, tc.end(proc))

			_, err := io.Copy(io.Discard, reader)
			require.NoError(t, err)
			require.False(t, isAlive(proc.PID()))
		})
	}
}

func TestEnd_NothingThere_IsDone(
	t *testing.T,
) {
	proc, err := newProcess(t.Context(), shell("exit 0"))
	require.NoError(t, err)
	<-proc.Done()

	require.NoError(t, End(t.Context(), proc.PID(), time.Minute, nil))
}

func TestIsAlive_FollowsTheProcess(t *testing.T) {
	cmd := exec.Command("ping", "-n", "120", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	pid := cmd.Process.Pid
	if !isAlive(pid) {
		t.Errorf("isAlive(%d) = false for a running process", pid)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if isAlive(pid) {
		t.Errorf("isAlive(%d) = true after the process ended", pid)
	}
	if isAlive(0) || isAlive(-1) {
		t.Error("isAlive must refuse a non positive pid")
	}
}
