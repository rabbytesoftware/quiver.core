package paths_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

// ensureCreatesDir verifies that calling fn creates the directory on disk.
func ensureCreatesDir(t *testing.T, fn func() (string, error)) {
	t.Helper()
	got, err := fn()
	require.NoError(t, err)
	info, statErr := os.Stat(got)
	require.NoError(t, statErr, "directory should exist after call")
	assert.True(t, info.IsDir())
}

func TestEvents_CreatesDir(t *testing.T) {
	ensureCreatesDir(t, paths.Events)
}

func TestEvents_ReturnsAbsolutePath(t *testing.T) {
	got, err := paths.Events()
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(got))
}

func TestStore_CreatesDir(t *testing.T) {
	ensureCreatesDir(t, paths.Store)
}

func TestStore_ReturnsAbsolutePath(t *testing.T) {
	got, err := paths.Store()
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(got))
}

func TestNamespaces_CreatesDir(t *testing.T) {
	ensureCreatesDir(t, paths.Namespaces)
}

func TestNamespaces_ReturnsAbsolutePath(t *testing.T) {
	got, err := paths.Namespaces()
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(got))
}

func TestLogs_CreatesDir(t *testing.T) {
	ensureCreatesDir(t, paths.Logs)
}

func TestLogs_ReturnsAbsolutePath(t *testing.T) {
	got, err := paths.Logs()
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(got))
}

func TestSelf_CreatesDir(t *testing.T) {
	ensureCreatesDir(t, paths.Self)
}

func TestSelf_ReturnsAbsolutePath(t *testing.T) {
	got, err := paths.Self()
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(got))
}

func TestBin_CreatesDir(t *testing.T) {
	ensureCreatesDir(t, paths.Bin)
}

func TestEvents_Idempotent(t *testing.T) {
	first, err := paths.Events()
	require.NoError(t, err)
	second, err := paths.Events()
	require.NoError(t, err)
	assert.Equal(t, first, second)
}

func TestConcurrentCalls_NoRace(t *testing.T) {
	// Run with -race to detect data races.
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = paths.Events()
			_, _ = paths.Store()
			_, _ = paths.Namespaces()
			_, _ = paths.Logs()
		}()
	}
	wg.Wait()
}

func TestEventsAt_CreatesDir(t *testing.T) {
	home := t.TempDir()
	got, err := paths.EventsAt(home)
	require.NoError(t, err)
	info, statErr := os.Stat(got)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
	assert.Contains(t, got, home)
}

func TestStoreAt_CreatesDir(t *testing.T) {
	home := t.TempDir()
	got, err := paths.StoreAt(home)
	require.NoError(t, err)
	info, statErr := os.Stat(got)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
	assert.Contains(t, got, home)
}

func TestNamespacesAt_CreatesDir(t *testing.T) {
	home := t.TempDir()
	got, err := paths.NamespacesAt(home)
	require.NoError(t, err)
	info, statErr := os.Stat(got)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
	assert.Contains(t, got, home)
}

func TestLogsAt_CreatesDir(t *testing.T) {
	home := t.TempDir()
	got, err := paths.LogsAt(home)
	require.NoError(t, err)
	info, statErr := os.Stat(got)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
	assert.Contains(t, got, home)
}

func TestSelfAt_CreatesDir(t *testing.T) {
	home := t.TempDir()
	got, err := paths.SelfAt(home)
	require.NoError(t, err)
	info, statErr := os.Stat(got)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
	assert.Contains(t, got, home)
}

func TestBinAt_CreatesDir(t *testing.T) {
	home := t.TempDir()
	got, err := paths.BinAt(home)
	require.NoError(t, err)
	info, statErr := os.Stat(got)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
	assert.Contains(t, got, home)
}

func TestEnsure_MkdirAllError_ReturnsError(t *testing.T) {
	// Create a regular file, then try to mkdir under it — guaranteed to fail.
	f, err := os.CreateTemp("", "paths-test-*")
	require.NoError(t, err)
	f.Close()
	t.Cleanup(func() { os.Remove(f.Name()) })

	badPath := filepath.Join(f.Name(), "subdir")
	_, gotErr := paths.Ensure(badPath)
	assert.Error(t, gotErr)
}

func TestSweepSelfAsides_RemovesOnlyAsides(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{paths.SelfAsidePrefix + "1", paths.SelfAsidePrefix + "20", "quiver", "quiver.new-1"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644))
	}

	paths.SweepSelfAsides(dir)

	left, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := []string{}
	for _, e := range left {
		names = append(names, e.Name())
	}
	assert.ElementsMatch(t, []string{"quiver", "quiver.new-1"}, names)
}

func TestSweepSelfAsides_MissingDirIsFine(t *testing.T) {
	assert.NotPanics(t, func() { paths.SweepSelfAsides(filepath.Join(t.TempDir(), "nope")) })
}

func TestRunAt_CreatesDir(t *testing.T) {
	home := t.TempDir()
	got, err := paths.RunAt(home)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "run"), got)
	info, statErr := os.Stat(got)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
}

func TestDownloads_CreatesDir(
	t *testing.T,
) {
	home := t.TempDir()
	t.Setenv("QUIVER_HOME", home)

	got, err := paths.Downloads()

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "downloads"), got)
	assert.DirExists(t, got)
}

func TestDownloadsAt_CreatesDir(
	t *testing.T,
) {
	home := t.TempDir()

	got, err := paths.DownloadsAt(home)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "downloads"), got)
	assert.DirExists(t, got)
}

func TestOutputAt_CreatesDir(
	t *testing.T,
) {
	home := t.TempDir()

	got, err := paths.OutputAt(home)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "output"), got)
	assert.DirExists(t, got)
}

func TestOutput_QuiverHomeSet_IsUnderIt(
	t *testing.T,
) {
	home := t.TempDir()
	t.Setenv("QUIVER_HOME", home)

	got, err := paths.Output()

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "output"), got)
}

func TestClones_IsUnderTheHome(
	t *testing.T,
) {
	home := t.TempDir()
	t.Setenv("QUIVER_HOME", home)

	usual, err := paths.Clones()
	require.NoError(t, err)
	at, err := paths.ClonesAt(home)
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(home, "clones"), usual)
	assert.Equal(t, usual, at)
	assert.DirExists(t, usual)
}
