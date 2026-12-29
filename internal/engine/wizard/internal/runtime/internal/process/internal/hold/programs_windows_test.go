package hold

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestPrograms_PrintIntoWhatTheyAreGiven(
	t *testing.T,
) {
	const git = `C:\Program Files\Git\`
	programs := map[string][]string{
		"cmd":        {"cmd", "/C", "echo hello"},
		"powershell": {"powershell", "-NoProfile", "-Command", "Write-Output hello"},
		"git echo":   {git + `usr\bin\echo.exe`, "hello"},
		"git bash":   {git + `bin\bash.exe`, "-c", "echo hello"},
		"python":     {"python", "-c", "print('hello')"},
		"node":       {"node", "-e", "console.log('hello')"},
	}
	for name, line := range programs {
		t.Run(name, func(t *testing.T) {
			if _, err := exec.LookPath(line[0]); err != nil {
				t.Skipf("not installed: %v", err)
			}
			path := filepath.Join(t.TempDir(), "output.log")
			require.NoError(t, os.WriteFile(path, []byte("before\n"), 0o600))
			program := exec.Command(line[0], line[1:]...)

			_, err := Start(t.Context(), program, path)

			require.NoError(t, err)
			require.NoError(t, program.Wait())
			printed, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Contains(t, string(printed), "before\nhello")
		})
	}
}

func TestPipe_IsHeldByWhoIsLeftBehindAndPrintsElsewhere(
	t *testing.T,
) {
	s := newStage(t)
	shell := leavingBehind(true)
	shell.Env = s.envOf("program")
	reading, writing, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = reading.Close() })
	shell.Stdout, shell.Stderr = writing, writing
	require.NoError(t, shell.Start())
	require.NoError(t, writing.Close())
	left := s.accept(t)
	require.NoError(t, shell.Wait())

	peek := windows.NewLazySystemDLL("kernel32.dll").NewProc("PeekNamedPipe")
	var there uint32
	isHeld, _, peekErr := peek.Call(reading.Fd(), 0, 0, 0, uintptr(unsafe.Pointer(&there)), 0)
	t.Logf("the pipe is held: %v (%v)", isHeld != 0, peekErr)
	require.NoError(t, left.Close())
	assert.NotZero(t, isHeld, "a pipe wasn't held")
}
