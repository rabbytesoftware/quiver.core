//go:build windows

package install_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/unpack/mocks"
)

func waitingProgram(
	t *testing.T,
) string {
	t.Helper()
	program, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	require.NoError(t, err)
	return string(program)
}

func startWaiting(
	t *testing.T,
	program string,
	dir string,
) (stop func()) {
	t.Helper()
	command := exec.Command(program, "/C", "echo ready& set /p line=")
	command.Dir = dir
	input, err := command.StdinPipe()
	require.NoError(t, err)
	output, err := command.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, command.Start())
	_, err = bufio.NewReader(output).ReadString('\n')
	require.NoError(t, err)
	stop = func() {
		_ = input.Close()
		_ = command.Wait()
	}
	t.Cleanup(stop)
	return stop
}

func installRelease(
	t *testing.T,
	workDir string,
	to string,
	version string,
	program string,
) error {
	t.Helper()
	files := map[string]string{"a.txt": version, "tool.exe": program, "z.txt": version}
	mocks.WriteFile(t, filepath.Join(workDir, "tool.download"), mocks.ZipFiles(t, files))
	return runPortable(t, linuxRequest(workDir), "tool.download", to, "")
}

func asidesIn(
	t *testing.T,
	dir string,
) []string {
	t.Helper()
	asides, err := filepath.Glob(filepath.Join(dir, ".*.quiver-old*"))
	require.NoError(t, err)
	return asides
}

func TestInstall_IntoTheWorkDirWhileItsProgramRuns_ReplacesEveryFile(
	t *testing.T,
) {
	workDir := t.TempDir()
	require.NoError(t, installRelease(t, workDir, ".", "v1", waitingProgram(t)))
	stop := startWaiting(t, filepath.Join(workDir, "tool.exe"), t.TempDir())

	require.NoError(t, installRelease(t, workDir, ".", "v2", "v2"))

	for _, name := range []string{"a.txt", "tool.exe", "z.txt"} {
		assert.Equal(t, "v2", mocks.ReadString(t, filepath.Join(workDir, name)))
	}
	assert.Len(t, asidesIn(t, workDir), 1)

	stop()
	require.NoError(t, installRelease(t, workDir, ".", "v3", "v3"))
	assert.Empty(t, asidesIn(t, workDir))
}

func TestInstall_ABareExecutableThatRuns_IsReplaced(
	t *testing.T,
) {
	workDir := t.TempDir()
	install := func(program string) error {
		mocks.WriteFile(t, filepath.Join(workDir, "tool.download"), []byte(program))
		return runPortableNamed(t, linuxRequest(workDir), "tool.download", ".", "tool.exe")
	}
	require.NoError(t, install(waitingProgram(t)))
	stop := startWaiting(t, filepath.Join(workDir, "tool.exe"), t.TempDir())

	require.NoError(t, install("MZ v2"))

	assert.Equal(t, "MZ v2", mocks.ReadString(t, filepath.Join(workDir, "tool.exe")))
	assert.Len(t, asidesIn(t, workDir), 1)

	stop()
	require.NoError(t, install("MZ v3"))
	assert.Empty(t, asidesIn(t, workDir))
}

func TestInstall_ItsOwnFolderWhileAnOldProgramRuns_IsUpdatedAgainAndAgain(
	t *testing.T,
) {
	workDir := t.TempDir()
	to := filepath.Join(workDir, "tool")
	require.NoError(t, installRelease(t, workDir, "tool", "v1", waitingProgram(t)))
	stop := startWaiting(t, filepath.Join(to, "tool.exe"), t.TempDir())

	for _, version := range []string{"v2", "v3", "v4"} {
		require.NoError(t, installRelease(t, workDir, "tool", version, version))
		assert.Equal(t, version, mocks.ReadString(t, filepath.Join(to, "tool.exe")))
	}
	assert.NotEmpty(t, asidesIn(t, workDir))

	stop()
	require.NoError(t, installRelease(t, workDir, "tool", "v5", "v5"))
	assert.Empty(t, asidesIn(t, workDir))
}

func TestInstall_ItsOwnFolderIsAProgramsCurrentDirectory_SaysSoAndKeepsIt(
	t *testing.T,
) {
	workDir := t.TempDir()
	to := filepath.Join(workDir, "tool")
	require.NoError(t, installRelease(t, workDir, "tool", "v1", waitingProgram(t)))
	startWaiting(t, filepath.Join(to, "tool.exe"), to)

	err := installRelease(t, workDir, "tool", "v2", "v2")

	require.ErrorContains(t, err, to)
	require.ErrorContains(t, err, "a program may be using it")
	assert.Equal(t, "v1", mocks.ReadString(t, filepath.Join(to, "a.txt")))
	assert.Equal(t, "v1", mocks.ReadString(t, filepath.Join(to, "z.txt")))
}
