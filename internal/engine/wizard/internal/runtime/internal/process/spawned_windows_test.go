//go:build windows

package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/job"
)

const (
	tellEnv    = "QUIVER_PROCESS_TELL"
	secretName = "secret"
)

func TestTell(
	t *testing.T,
) {
	asked, isAsked := os.LookupEnv(tellEnv)
	if !isAsked {
		t.Skip("runs only as the child of the tests of spawn")
	}
	handle, _ := strconv.Atoi(asked)
	place := make([]uint16, windows.MAX_LONG_PATH)
	found, _ := windows.GetFinalPathNameByHandle(windows.Handle(handle), &place[0], uint32(len(place)), 0)
	folder, err := os.Getwd()
	require.NoError(t, err)
	console, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	_, err = os.Stdout.WriteString(strings.Join([]string{
		strings.Join(os.Args[2:], "|"),
		folder,
		strings.Join(os.Environ(), "|"),
		strconv.FormatBool(strings.HasSuffix(windows.UTF16ToString(place[:found]), secretName)),
		strconv.FormatBool(console != 0),
		"",
	}, "\n"))
	require.NoError(t, err)
	os.Exit(0)
}

func telling(
	t *testing.T,
	secret *os.File,
) (cmd *exec.Cmd, printed string) {
	t.Helper()
	printed = filepath.Join(t.TempDir(), "printed")
	out, err := os.Create(printed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = out.Close() })
	cmd = exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestTell$", `a "b" c\`, "", "é")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "zz=1", "ZZ=2", "aa=3", tellEnv+"="+strconv.Itoa(int(secret.Fd())))
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd, printed
}

func TestSpawn_GivesTheProgramWhatOsExecGivesIt(
	t *testing.T,
) {
	secret, err := os.Create(filepath.Join(t.TempDir(), secretName))
	require.NoError(t, err)
	t.Cleanup(func() { _ = secret.Close() })
	require.NoError(t, windows.SetHandleInformation(windows.Handle(secret.Fd()), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT))
	theirs, want := telling(t, secret)
	require.NoError(t, theirs.Run())
	ours, got := telling(t, secret)
	ours.Dir = theirs.Dir
	inside, err := job.EndingWithUs()
	require.NoError(t, err)
	t.Cleanup(inside.Close)

	begun, err := spawn(ours, inside.Handle())
	require.NoError(t, err)
	members, err := inside.Members()
	require.NoError(t, err)
	assert.Equal(t, []int{begun.process.Pid}, members)
	_, err = windows.ResumeThread(begun.thread)
	require.NoError(t, err)
	state, err := begun.process.Wait()
	require.NoError(t, err)

	assert.Equal(t, 0, state.ExitCode())
	asBefore, err := os.ReadFile(want)
	require.NoError(t, err)
	printed, err := os.ReadFile(got)
	require.NoError(t, err)
	assert.Contains(t, string(printed), "ZZ=2")
	assert.NotContains(t, string(printed), "zz=1")
	assert.Equal(t, string(asBefore), string(printed))
}

func TestSpawn_NoSuchProgram_SaysSo(
	t *testing.T,
) {
	inside, err := job.EndingWithUs()
	require.NoError(t, err)
	t.Cleanup(inside.Close)
	cmd := exec.CommandContext(t.Context(), filepath.Join(t.TempDir(), "missing.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{}

	_, err = spawn(cmd, inside.Handle())

	assert.ErrorIs(t, err, os.ErrNotExist)
}
