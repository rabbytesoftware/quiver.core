package vault

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

const (
	games       = domain.Namespace("github.com/u/games")
	otherGames  = domain.Namespace("github.com/u/games@v1")
	arrowsOwn   = `{"cards": 52}`
	likeAnEntry = `{"collection": {"Namespace": "github.com/u/games"}, "cached_at": "2001-01-01T00:00:00Z"}`
)

func TestCachedCollections(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	for _, ns := range []domain.Namespace{games, otherGames} {
		_, err := v.PutCollection(ctx, ns, &domain.Collection{})
		require.NoError(t, err)
	}
	writeFile(t, filepath.Join(nsDir, "stray.txt"), "x")
	dir := workDirWithSave(t, v, stableRow)
	kept := []string{
		filepath.Join(dir, quiverFilename),
		filepath.Join(nsDir, "github.com", "u", "r@beta", quiverFilename),
		filepath.Join(dir, "data", quiverFilename),
		filepath.Join(nsDir, "github.com", "u", "games", "cs2@stable", quiverFilename),
		filepath.Join(nsDir, "github.com", "u", "bare", "deep", "deeper", quiverFilename),
	}
	contents := []string{arrowsOwn, likeAnEntry, likeAnEntry, arrowsOwn, likeAnEntry}
	for i, path := range kept {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		writeFile(t, path, contents[i])
	}

	listed, err := v.ListCachedCollections(ctx)
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.Namespace{games, otherGames, betaRow}, listed)

	later := openVault(t, nsDir).(*store)
	later.clock = fixedClock(time.Now().Add(2 * time.Hour))
	later.sweep()

	for i, path := range kept {
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, contents[i], string(got))
	}
	listed, err = v.ListCachedCollections(ctx)
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.Namespace{otherGames, betaRow}, listed)
}

func TestListCachedCollections_UnreadableFolderRecord(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	_, err := v.PutCollection(ctx, games, &domain.Collection{})
	require.NoError(t, err)
	writeFile(t, filepath.Join(nsDir, "folders.json"), "{")

	listed, err := v.ListCachedCollections(ctx)

	require.ErrorIs(t, err, ErrFoldersUnreadable)
	assert.Empty(t, listed)
}

func TestCachedCollections_FileOfACutNameWithoutItsNamespace_IsLeftAlone(
	t *testing.T,
) {
	nsDir := t.TempDir()
	dir := filepath.Join(nsDir, "github.com", "u", "c@x"+pathsafe.CutMark+"abc")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	writeFile(t, filepath.Join(dir, quiverFilename), likeAnEntry)

	listed, err := openVault(t, nsDir).ListCachedCollections(context.Background())

	require.NoError(t, err)
	assert.Empty(t, listed)
}

func TestCachedCollections_FolderThatIsNone(
	t *testing.T,
) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, path string)
		wantErr bool
	}{
		{name: "not made yet", arrange: func(*testing.T, string) {}},
		{
			name:    "a file",
			arrange: func(t *testing.T, path string) { writeFile(t, path, "x") },
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openVault(t, t.TempDir()).(*store)
			s.namespacesPath = filepath.Join(t.TempDir(), "namespaces")
			tt.arrange(t, s.namespacesPath)

			listed, err := s.ListCachedCollections(context.Background())

			assert.Equal(t, tt.wantErr, err != nil, "error: %v", err)
			assert.Equal(t, []domain.Namespace{}, listed)
			assert.NotPanics(t, s.sweep)
		})
	}
}

func TestVault_SelectorCollection_RoundTrips(
	t *testing.T,
) {
	nsDir := t.TempDir()
	base := time.Now()
	v, err := NewWithClock(t.TempDir(), nsDir, time.Hour, func() time.Time { return base })
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	ns := domain.Namespace("github.com/u/c@v1.*")

	path, err := v.PutCollection(context.Background(), ns, &domain.Collection{Namespace: ns})
	require.NoError(t, err)
	assertWindowsSafe(t, nsDir, path)

	listed, err := v.ListCachedCollections(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{ns}, listed)

	later, err := NewWithClock(t.TempDir(), nsDir, time.Hour, func() time.Time { return base.Add(2 * time.Hour) })
	require.NoError(t, err)
	t.Cleanup(func() { _ = later.Close() })
	later.(*store).sweepCollections()
	assert.FileExists(t, path, "the sweep never enters the folder of a version")
}

func TestVault_LongSelectorCollection_IsListedAndNeverSwept(
	t *testing.T,
) {
	nsDir := t.TempDir()
	base := time.Now()
	v, err := NewWithClock(t.TempDir(), nsDir, time.Hour, func() time.Time { return base })
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	ns := domain.Namespace("github.com/u/c@release-" + strings.Repeat("x", 240))

	path, err := v.PutCollection(context.Background(), ns, &domain.Collection{Namespace: ns})
	require.NoError(t, err)

	listed, err := v.ListCachedCollections(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{ns}, listed)

	later, err := NewWithClock(t.TempDir(), nsDir, time.Hour, func() time.Time { return base.Add(2 * time.Hour) })
	require.NoError(t, err)
	t.Cleanup(func() { _ = later.Close() })
	later.(*store).sweepCollections()
	assert.FileExists(t, path, "the sweep never enters the folder of a version")
}
