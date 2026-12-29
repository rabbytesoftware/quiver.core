package hold

import (
	"io"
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
	accesses := map[string]int{"append": os.O_WRONLY | os.O_APPEND, "write": os.O_WRONLY}
	for name, line := range programs {
		for access, flags := range accesses {
			t.Run(name+" "+access, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "output.log")
				require.NoError(t, os.WriteFile(path, []byte("before\n"), 0o600))
				output, err := os.OpenFile(path, flags, 0)
				require.NoError(t, err)
				_, err = output.Seek(0, io.SeekEnd)
				require.NoError(t, err)
				program := exec.Command(line[0], line[1:]...)
				program.Stdout, program.Stderr = output, output
				ran := program.Run()
				require.NoError(t, output.Close())
				printed, err := os.ReadFile(path)
				require.NoError(t, err)
				t.Logf("ran: %v, printed: %q", ran, printed)
				assert.Contains(t, string(printed), "before\nhello")
			})
		}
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
