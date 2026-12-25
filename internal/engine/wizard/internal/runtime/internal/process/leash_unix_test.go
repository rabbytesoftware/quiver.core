//go:build darwin || linux

package process

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func leashed(
	t *testing.T,
	line string,
) (*exec.Cmd, *leash) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", "-c", line)
	held, err := newLeash(cmd)
	require.NoError(t, err)
	return cmd, held
}

func begin(
	t *testing.T,
	cmd *exec.Cmd,
	held *leash,
) {
	t.Helper()
	require.NoError(t, held.start(cmd))
}

func TestLeash_LetRun_GivesTheProgramWhatItHadWithoutIt(
	t *testing.T,
) {
	const line = "env; echo ---; echo $0 $# $PPID; (true <&3) 2>/dev/null && echo open; exit 3"
	t.Setenv("go", "mine")
	t.Setenv("SHLVL", "3")
	free, asBefore := exec.CommandContext(t.Context(), "sh", "-c", line), &bytes.Buffer{}
	free.Stdout = asBefore
	require.Error(t, free.Run())
	cmd, held := leashed(t, line)
	defer held.release()
	printed := &bytes.Buffer{}
	cmd.Stdout = printed
	begin(t, cmd, held)

	require.NoError(t, held.letRun(cmd.Process.Pid))

	require.Error(t, cmd.Wait())
	assert.Equal(t, 3, cmd.ProcessState.ExitCode())
	variables, rest := toldBy(t, printed)
	variablesBefore, restBefore := toldBy(t, asBefore)
	assert.ElementsMatch(t, variablesBefore, variables)
	assert.Equal(t, restBefore, rest)
}

func toldBy(
	t *testing.T,
	printed *bytes.Buffer,
) (variables []string, rest string) {
	t.Helper()
	environment, rest, isWhole := strings.Cut(printed.String(), "\n---\n")
	require.True(t, isWhole)
	return strings.Split(environment, "\n"), rest
}

func TestLeash_LetRun_WordsBehindTheLineStayAsTheyAre(
	t *testing.T,
) {
	cmd := exec.CommandContext(t.Context(), "sh", "-c", "echo $0 $1", "name", "first")
	held, err := newLeash(cmd)
	require.NoError(t, err)
	defer held.release()
	printed := &bytes.Buffer{}
	cmd.Stdout = printed
	begin(t, cmd, held)

	require.NoError(t, held.letRun(cmd.Process.Pid))

	require.NoError(t, cmd.Wait())
	assert.Equal(t, "name first\n", printed.String())
}

func TestLeash_Released_EndsWithoutRunning(
	t *testing.T,
) {
	mark := filepath.Join(t.TempDir(), "mark")
	cmd, held := leashed(t, "touch '"+mark+"'")
	begin(t, cmd, held)

	held.release()

	require.Error(t, cmd.Wait())
	assert.NoFileExists(t, mark)
}

func TestLeash_ItIsGoneAlready_IsNoFailure(
	t *testing.T,
) {
	cmd, held := leashed(t, "true")
	defer held.release()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	begin(t, cmd, held)
	require.NoError(t, syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL))
	require.Error(t, cmd.Wait())

	assert.NoError(t, held.letRun(cmd.Process.Pid))
}

func TestLeash_AProgramWithoutAShell_IsNotHeld(
	t *testing.T,
) {
	cmd := exec.CommandContext(t.Context(), "true")
	held, err := newLeash(cmd)
	require.NoError(t, err)
	begin(t, cmd, held)

	require.NoError(t, held.letRun(cmd.Process.Pid))
	held.release()

	require.NoError(t, cmd.Wait())
	assert.Equal(t, []string{"true"}, cmd.Args)
}
