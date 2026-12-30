package opened

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const asApp = "QUIVER_TEST_AS_APP"

func TestMain(
	m *testing.M,
) {
	if os.Getenv(asApp) == "" {
		os.Exit(m.Run())
	}
	_, _ = os.Stdout.WriteString("open")
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func placeApp(
	t testing.TB,
) string {
	t.Helper()
	own, err := os.Executable()
	require.NoError(t, err)
	content, err := os.ReadFile(own)
	require.NoError(t, err)
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	app := filepath.Join(folder, "a-rather-long-editor-name.exe")
	require.NoError(t, os.WriteFile(app, content, 0o700))
	return app
}

func open(
	t testing.TB,
	app string,
) int32 {
	t.Helper()
	cmd := exec.Command(app)
	cmd.Env = append(os.Environ(), asApp+"=1")
	input, err := cmd.StdinPipe()
	require.NoError(t, err)
	output, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = input.Close()
		_ = cmd.Wait()
	})
	_, err = io.ReadFull(output, make([]byte, len("open")))
	require.NoError(t, err)
	return int32(cmd.Process.Pid)
}

func TestOldestOf_FindsAProgramByItsExecutable(
	t *testing.T,
) {
	app, namesake, closed := placeApp(t), placeApp(t), placeApp(t)
	first := open(t, app)
	open(t, app)
	other := open(t, namesake)

	found, err := OldestOf(context.Background(), []string{app, namesake, closed})

	require.NoError(t, err)
	assert.Equal(t, map[string]int32{app: first, namesake: other}, found)
}

func TestIsSameFile_OnlyTheFileItselfCounts(
	t *testing.T,
) {
	folder := t.TempDir()
	app, copied := filepath.Join(folder, "app"), filepath.Join(folder, "copy", "app")
	require.NoError(t, os.Mkdir(filepath.Dir(copied), 0o700))
	require.NoError(t, os.WriteFile(app, nil, 0o600))
	require.NoError(t, os.WriteFile(copied, nil, 0o600))
	testCases := []struct {
		name       string
		executable string
		path       string
		want       bool
	}{
		{name: "the file", executable: app, path: app, want: true},
		{name: "the same name elsewhere", executable: app, path: copied},
		{name: "another name", executable: app, path: filepath.Join(folder, "tool")},
		{name: "a relative path", executable: app, path: "app"},
		{name: "no path", executable: app},
		{name: "the app is gone", executable: filepath.Join(folder, "gone"), path: filepath.Join(folder, "gone")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, isSameFile(tc.executable, tc.path))
		})
	}
}

func TestIsOlder_AProgramThatIsGone_IsNever(
	t *testing.T,
) {
	const gone = int32(1<<31 - 1)
	own := int32(os.Getpid())

	assert.False(t, isOlder(context.Background(), gone, own))
	assert.True(t, isOlder(context.Background(), own, gone))
}

func BenchmarkOldestOf_FiftyApps(
	b *testing.B,
) {
	folder := b.TempDir()
	apps := make([]string, 0, 50)
	for range 50 {
		app, err := os.CreateTemp(folder, "app")
		require.NoError(b, err)
		require.NoError(b, app.Close())
		apps = append(apps, app.Name())
	}

	for b.Loop() {
		_, err := OldestOf(context.Background(), apps)
		require.NoError(b, err)
	}
}
