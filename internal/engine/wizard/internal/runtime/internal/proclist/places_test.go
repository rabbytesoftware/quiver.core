package proclist_test

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func TestPlacesOf_AreItsAbsoluteArgumentsAndWhereItWorks(
	t *testing.T,
) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	script := filepath.Join(folder, "a script.py")
	child := exec.CommandContext(t.Context(), os.Args[0], "run", script, "relative/script.py", "--config="+script)
	child.Dir, child.Env = folder, append(os.Environ(), waitEnv+"=1")
	stdin, err := child.StdinPipe()
	require.NoError(t, err)
	stdout, err := child.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, child.Start())
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = child.Wait()
	})
	_, err = stdin.Write([]byte{'\n'})
	require.NoError(t, err)
	_, err = io.ReadFull(stdout, make([]byte, 1))
	require.NoError(t, err)
	want := []string{os.Args[0], script}
	if runtime.GOOS != "windows" {
		want = append(want, folder)
	}

	assert.Equal(t, want, proclist.PlacesOf(child.Process.Pid))
	assert.Empty(t, proclist.PlacesOf(0))
}
