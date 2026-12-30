package vault

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/mocks"
)

func newTestVault(t *testing.T) Vault {
	t.Helper()
	v, err := New(t.TempDir(), t.TempDir(), time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	return v
}

var testManifest = ManifestFile{Content: []byte("# test arrow"), Filename: "ARROW.md"}

// GetArrow

func TestGetArrow_NotCached(t *testing.T) {
	v := newTestVault(t)

	_, err := v.GetArrow(context.Background(), mocks.Namespace())

	assert.ErrorIs(t, err, ErrNotCached)
}

func TestGetArrow_Fresh(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	err := v.PutArrow(context.Background(), ns, testManifest)
	require.NoError(t, err)

	got, err := v.GetArrow(context.Background(), ns)

	require.NoError(t, err)
	assert.Equal(t, testManifest.Content, got.Content)
	assert.Equal(t, testManifest.Filename, got.Filename)
}

func TestGetArrow_ReturnsTheReleaseTheManifestWasReadAt(t *testing.T) {
	testCases := []struct {
		name   string
		ref    string
		commit string
	}{
		{name: "known release", ref: "v1.0.0", commit: "0123abc"},
		{name: "unknown release"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			v := newTestVault(t)
			ns := mocks.Namespace()
			file := testManifest
			file.Ref = tc.ref
			file.Commit = tc.commit

			require.NoError(t, v.PutArrow(context.Background(), ns, file))
			got, err := v.GetArrow(context.Background(), ns)

			require.NoError(t, err)
			assert.Equal(t, tc.ref, got.Ref)
			assert.Equal(t, tc.commit, got.Commit)
		})
	}
}

func TestGetArrow_InvalidNamespace(t *testing.T) {
	v := newTestVault(t)

	_, err := v.GetArrow(context.Background(), domain.Namespace(""))

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

func TestGetArrow_Stale(t *testing.T) {
	vaultDir := t.TempDir()
	nsDir := t.TempDir()
	base := time.Now()
	v, err := NewWithClock(vaultDir, nsDir, time.Hour, func() time.Time { return base })
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	ns := mocks.Namespace()
	require.NoError(t, v.PutArrow(context.Background(), ns, testManifest))

	// Advance clock past TTL
	vWithStaleClock, err := NewWithClock(vaultDir, nsDir, time.Hour, func() time.Time {
		return base.Add(2 * time.Hour)
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = vWithStaleClock.Close() })

	file, err := vWithStaleClock.GetArrow(context.Background(), ns)
	assert.ErrorIs(t, err, ErrStale)
	// Content still returned on stale
	assert.Equal(t, testManifest.Content, file.Content)
}

// PutArrowNotFound

func TestPutArrowNotFound_ThenGetArrow_ReturnsConfirmedAbsent(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	require.NoError(t, v.PutArrowNotFound(context.Background(), ns, ""))

	_, err := v.GetArrow(context.Background(), ns)

	assert.ErrorIs(t, err, ErrConfirmedAbsent)
}

func TestPutArrowNotFound_ReportsTheCommitItWasRecordedFor(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	require.NoError(t, v.PutArrowNotFound(context.Background(), ns, "c2"))

	file, err := v.GetArrow(context.Background(), ns)

	assert.ErrorIs(t, err, ErrConfirmedAbsent)
	assert.Equal(t, "c2", file.Commit)
	assert.Empty(t, file.Content)
}

func TestPutArrowNotFound_InvalidNamespace(t *testing.T) {
	v := newTestVault(t)

	err := v.PutArrowNotFound(context.Background(), domain.Namespace(""), "")

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

// TestPutArrowNotFound_ExpiresAfterTTL_RefetchIsPossibleAgain proves the
// full loop through the public interface: a confirmed-absent marker stops
// reporting ErrConfirmedAbsent once its TTL has passed, reporting
// ErrNotCached instead — the same "try again live" signal a never-cached
// namespace gives.
func TestPutArrowNotFound_ExpiresAfterTTL_RefetchIsPossibleAgain(t *testing.T) {
	vaultDir := t.TempDir()
	nsDir := t.TempDir()
	base := time.Now()
	v, err := NewWithClock(vaultDir, nsDir, time.Hour, func() time.Time { return base })
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	ns := mocks.Namespace()
	require.NoError(t, v.PutArrowNotFound(context.Background(), ns, ""))

	_, err = v.GetArrow(context.Background(), ns)
	require.ErrorIs(t, err, ErrConfirmedAbsent)

	vAfterTTL, err := NewWithClock(vaultDir, nsDir, time.Hour, func() time.Time {
		return base.Add(2 * time.Hour)
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = vAfterTTL.Close() })

	_, err = vAfterTTL.GetArrow(context.Background(), ns)
	assert.ErrorIs(t, err, ErrNotCached)
}

// GetCollection

func TestGetCollection_NotCached(t *testing.T) {
	v := newTestVault(t)

	_, _, err := v.GetCollection(context.Background(), mocks.Namespace())

	assert.ErrorIs(t, err, ErrNotCached)
}

func TestGetCollection_Fresh(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()
	quiver := mocks.Quiver()

	_, err := v.PutCollection(context.Background(), ns, quiver)
	require.NoError(t, err)

	got, path, err := v.GetCollection(context.Background(), ns)

	require.NoError(t, err)
	assert.Equal(t, quiver.Meta.Name, got.Collection.Meta.Name)
	assert.NotEmpty(t, path)
}

func TestGetCollection_InvalidNamespace(t *testing.T) {
	v := newTestVault(t)

	_, _, err := v.GetCollection(context.Background(), domain.Namespace(""))

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

// PutArrow

func TestPutArrow_CreatesFile(t *testing.T) {
	v := newTestVault(t)

	err := v.PutArrow(context.Background(), mocks.Namespace(), testManifest)

	require.NoError(t, err)
}

func TestPutArrow_OverwritesExisting(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	file1 := ManifestFile{Content: []byte("first"), Filename: "ARROW.md"}
	file2 := ManifestFile{Content: []byte("second"), Filename: "ARROW.md"}

	require.NoError(t, v.PutArrow(context.Background(), ns, file1))
	require.NoError(t, v.PutArrow(context.Background(), ns, file2))

	got, err := v.GetArrow(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, file2.Content, got.Content)
}

func TestPutArrow_InvalidNamespace(t *testing.T) {
	v := newTestVault(t)

	err := v.PutArrow(context.Background(), domain.Namespace(""), testManifest)

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

func TestPutArrow_CreatesWorkdir(t *testing.T) {
	vaultDir := t.TempDir()
	nsDir := t.TempDir()
	v, err := New(vaultDir, nsDir, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	ns := mocks.Namespace()

	require.NoError(t, v.PutArrow(context.Background(), ns, testManifest))

	s := v.(*store)
	workdir, err := s.namespacePath(ns)
	require.NoError(t, err)
	_, err = os.Stat(workdir)
	require.NoError(t, err, "workdir should exist on disk")
}

// WorkDir

func TestWorkDir_CreatesAndReturnsPath(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	dir, err := v.WorkDir(context.Background(), ns)

	require.NoError(t, err)
	assert.NotEmpty(t, dir)
	_, statErr := os.Stat(dir)
	assert.NoError(t, statErr, "workdir should exist on disk after WorkDir call")
}

func TestWorkDir_Idempotent(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	dir1, err := v.WorkDir(context.Background(), ns)
	require.NoError(t, err)
	dir2, err := v.WorkDir(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, dir1, dir2)
}

func TestWorkDir_InvalidNamespace_ReturnsError(t *testing.T) {
	v := newTestVault(t)

	_, err := v.WorkDir(context.Background(), domain.Namespace("../../../etc/passwd"))

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

// PutCollection

func TestPutCollection_CreatesFile(t *testing.T) {
	v := newTestVault(t)

	path, err := v.PutCollection(context.Background(), mocks.Namespace(), mocks.Quiver())

	require.NoError(t, err)
	assert.NotEmpty(t, path)
}

func TestPutCollection_InvalidNamespace(t *testing.T) {
	v := newTestVault(t)

	_, err := v.PutCollection(context.Background(), domain.Namespace(""), mocks.Quiver())

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

// DeleteWorkDir

func TestDeleteWorkDir_RemovesDirectoryAndEmptyParents(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace() // "example.com/user/repo"

	dir, err := v.WorkDir(context.Background(), ns)
	require.NoError(t, err)
	require.DirExists(t, dir)

	require.NoError(t, v.DeleteWorkDir(context.Background(), ns))

	assert.NoDirExists(t, dir)
	assert.NoDirExists(t, filepath.Dir(dir))               // user/
	assert.NoDirExists(t, filepath.Dir(filepath.Dir(dir))) // example.com/
}

func TestDeleteWorkDir_KeepsNonEmptyParents(t *testing.T) {
	v := newTestVault(t)
	ns1 := domain.Namespace("example.com/user/repo-a")
	ns2 := domain.Namespace("example.com/user/repo-b")

	dir1, err := v.WorkDir(context.Background(), ns1)
	require.NoError(t, err)
	_, err = v.WorkDir(context.Background(), ns2)
	require.NoError(t, err)

	require.NoError(t, v.DeleteWorkDir(context.Background(), ns1))

	// user/ still has repo-b — must not be removed
	assert.NoDirExists(t, dir1)
	assert.DirExists(t, filepath.Dir(dir1)) // user/ still present
}

func TestDeleteWorkDir_Idempotent(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	require.NoError(t, v.DeleteWorkDir(context.Background(), ns))
	require.NoError(t, v.DeleteWorkDir(context.Background(), ns))
}

func TestDeleteWorkDir_InvalidNamespace_ReturnsError(t *testing.T) {
	v := newTestVault(t)

	err := v.DeleteWorkDir(context.Background(), domain.Namespace("../../../etc/passwd"))

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

// DeleteArrow

func TestDeleteArrow_RemovesFile(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	require.NoError(t, v.PutArrow(context.Background(), ns, testManifest))

	require.NoError(t, v.DeleteArrow(context.Background(), ns))

	_, err := v.GetArrow(context.Background(), ns)
	assert.ErrorIs(t, err, ErrNotCached)
}

func TestDeleteArrow_Idempotent(t *testing.T) {
	v := newTestVault(t)

	assert.NoError(t, v.DeleteArrow(context.Background(), mocks.Namespace()))
}

func TestDeleteArrow_InvalidNamespace(t *testing.T) {
	v := newTestVault(t)

	err := v.DeleteArrow(context.Background(), domain.Namespace(""))

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

// DeleteCollection

func TestDeleteCollection_RemovesFile(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	_, err := v.PutCollection(context.Background(), ns, mocks.Quiver())
	require.NoError(t, err)

	require.NoError(t, v.DeleteCollection(context.Background(), ns))

	_, _, err = v.GetCollection(context.Background(), ns)
	assert.ErrorIs(t, err, ErrNotCached)
}

func TestDeleteCollection_Idempotent(t *testing.T) {
	v := newTestVault(t)

	assert.NoError(t, v.DeleteCollection(context.Background(), mocks.Namespace()))
}

func TestDeleteCollection_InvalidNamespace(t *testing.T) {
	v := newTestVault(t)

	err := v.DeleteCollection(context.Background(), domain.Namespace(""))

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

// Coexistence

func TestArrowAndQuiverCoexist(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()
	quiver := mocks.Quiver()

	require.NoError(t, v.PutArrow(context.Background(), ns, testManifest))
	_, err := v.PutCollection(context.Background(), ns, quiver)
	require.NoError(t, err)

	gotArrow, err := v.GetArrow(context.Background(), ns)
	require.NoError(t, err)
	gotQuiver, _, err := v.GetCollection(context.Background(), ns)
	require.NoError(t, err)

	assert.Equal(t, testManifest.Content, gotArrow.Content)
	assert.Equal(t, quiver.Meta.Name, gotQuiver.Collection.Meta.Name)
}

// Concurrency

func TestPutArrow_Concurrent(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v.PutArrow(context.Background(), ns, testManifest)
		}()
	}
	wg.Wait()

	_, err := v.GetArrow(context.Background(), ns)
	assert.NoError(t, err)
}

func TestConcurrentGetPutArrow(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	require.NoError(t, v.PutArrow(context.Background(), ns, testManifest))

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			v.GetArrow(context.Background(), ns)
		}()
		go func() {
			defer wg.Done()
			v.PutArrow(context.Background(), ns, testManifest)
		}()
	}
	wg.Wait()
}

func TestConcurrentDeleteGetArrow(t *testing.T) {
	v := newTestVault(t)
	ns := mocks.Namespace()

	require.NoError(t, v.PutArrow(context.Background(), ns, testManifest))

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			v.DeleteArrow(context.Background(), ns)
		}()
		go func() {
			defer wg.Done()
			v.GetArrow(context.Background(), ns)
		}()
	}
	wg.Wait()
}

// ListVersions

func TestListVersions_ThreeVersions(t *testing.T) {
	v := newTestVault(t)
	bare := domain.Namespace("example.com/user/repo")
	ns1 := domain.Namespace("example.com/user/repo@v1.0.0")
	ns2 := domain.Namespace("example.com/user/repo@v2.0.0")
	ns3 := domain.Namespace("example.com/user/repo@v3.0.0")

	require.NoError(t, v.PutArrow(context.Background(), ns1, testManifest))
	require.NoError(t, v.PutArrow(context.Background(), ns2, testManifest))
	require.NoError(t, v.PutArrow(context.Background(), ns3, testManifest))

	versions, err := v.ListVersions(context.Background(), bare)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"v1.0.0", "v2.0.0", "v3.0.0"}, versions)
}

func TestListVersions_NoVersions(t *testing.T) {
	v := newTestVault(t)
	bare := domain.Namespace("example.com/user/repo")

	versions, err := v.ListVersions(context.Background(), bare)

	require.NoError(t, err)
	assert.Empty(t, versions)
}

func TestListVersions_NonExistentNamespace(t *testing.T) {
	v := newTestVault(t)

	versions, err := v.ListVersions(context.Background(), domain.Namespace("example.com/nonexistent/repo"))

	require.NoError(t, err)
	assert.Empty(t, versions)
}

func TestListVersions_InvalidNamespace_ReturnsEmpty(t *testing.T) {
	v := newTestVault(t)

	versions, err := v.ListVersions(context.Background(), domain.Namespace(""))

	require.NoError(t, err)
	assert.Empty(t, versions)
}

func TestListVersions_SingleSegmentNamespace_ReturnsEmpty(t *testing.T) {
	v := newTestVault(t)

	versions, err := v.ListVersions(context.Background(), domain.Namespace("singlerepo"))

	require.NoError(t, err)
	assert.Empty(t, versions)
}

// NamespaceLock

func TestNamespaceLock_SecondCallReturnsSameLock(t *testing.T) {
	v := newTestVault(t)
	s := v.(*store)

	m1 := s.namespaceLock("example.com/user/repo")
	m2 := s.namespaceLock("example.com/user/repo")

	assert.Same(t, m1, m2)
}

func TestNamespaceLock_DifferentKeysGetDifferentLocks(t *testing.T) {
	v := newTestVault(t)
	s := v.(*store)

	m1 := s.namespaceLock("key1")
	m2 := s.namespaceLock("key2")

	assert.NotSame(t, m1, m2)
}

func TestNamespaceLock_ConcurrentLockCreation(t *testing.T) {
	v := newTestVault(t)
	s := v.(*store)

	const numGoroutines = 200
	key := "race-key"
	results := make(chan *sync.Mutex, numGoroutines)
	var wg sync.WaitGroup
	startSignal := make(chan struct{})

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startSignal
			results <- s.namespaceLock(key)
		}()
	}

	close(startSignal)
	wg.Wait()
	close(results)

	var firstLock *sync.Mutex
	for lock := range results {
		if firstLock == nil {
			firstLock = lock
		}
		assert.Same(t, firstLock, lock, "Got different lock instances under race")
	}

	assert.Same(t, firstLock, s.locks[key])
}

// Search index

func TestVault_PutArrow_WithMeta_IsSearchable(t *testing.T) {
	dir := t.TempDir()
	v, err := New(filepath.Join(dir, "vault"), filepath.Join(dir, "ns"), 24*time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	meta := IndexMeta{Arrow: domain.ArrowMeta{Name: "Chromium", Description: "browser"}}
	require.NoError(t, v.PutArrow(context.Background(), "github.com/u/r@v1", ManifestFile{
		Content: []byte("x"), Filename: "ARROW.md", Meta: &meta,
	}))

	rows, err := v.SearchArrows(context.Background(), IndexQuery{Text: "chrom", Limit: 10})
	require.NoError(t, err)
	require.Len(t, rows, 1)
}

func TestVault_PutArrow_InferredMeta_SearchKeepsGenerator(t *testing.T) {
	dir := t.TempDir()
	v, err := New(filepath.Join(dir, "vault"), filepath.Join(dir, "ns"), 24*time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	generator := &domain.ArrowGenerator{Name: "fletcher/1", Confidence: "low"}
	meta := IndexMeta{Arrow: domain.ArrowMeta{Name: "Chromium", Generator: generator}}
	require.NoError(t, v.PutArrow(context.Background(), "github.com/u/r@v1", ManifestFile{
		Content: []byte("x"), Filename: "ARROW.md", Meta: &meta,
	}))

	rows, err := v.SearchArrows(context.Background(), IndexQuery{Text: "chrom", Limit: 10})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, generator, rows[0].Meta.Arrow.Generator)
	require.Equal(t, domain.ArrowOriginInferred, domain.Arrow{ArrowMeta: rows[0].Meta.Arrow}.Origin())
}

func TestVault_PutArrow_WithoutMeta_IsNotIndexed(t *testing.T) {
	dir := t.TempDir()
	v, err := New(filepath.Join(dir, "vault"), filepath.Join(dir, "ns"), 24*time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	require.NoError(t, v.PutArrow(context.Background(), "github.com/u/r@v1", ManifestFile{
		Content: []byte("x"), Filename: "ARROW.md",
	}))

	rows, err := v.SearchArrows(context.Background(), IndexQuery{Text: "chrom", Limit: 10})
	require.NoError(t, err)
	require.Empty(t, rows)

	got, err := v.GetArrow(context.Background(), "github.com/u/r@v1")
	require.NoError(t, err)
	require.Equal(t, []byte("x"), got.Content, "bytes must still be cached")
}

func TestVault_PutArrow_IndexWriteError(t *testing.T) {
	dir := t.TempDir()
	v, err := New(filepath.Join(dir, "vault"), filepath.Join(dir, "ns"), 24*time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	require.NoError(t, v.(*store).idx.db.Exec(`DROP TABLE vault_arrows`).Error)

	meta := IndexMeta{Arrow: domain.ArrowMeta{Name: "Chromium"}}
	err = v.PutArrow(context.Background(), "github.com/u/r@v1", ManifestFile{
		Content: []byte("x"), Filename: "ARROW.md", Meta: &meta,
	})
	assert.Error(t, err)
}

func TestVault_DeleteArrow_KeepsIndexRow(t *testing.T) {
	dir := t.TempDir()
	v, err := New(filepath.Join(dir, "vault"), filepath.Join(dir, "ns"), 24*time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	meta := IndexMeta{Arrow: domain.ArrowMeta{Name: "Chromium"}}
	require.NoError(t, v.PutArrow(context.Background(), "github.com/u/r@v1", ManifestFile{
		Content: []byte("x"), Filename: "ARROW.md", Meta: &meta,
	}))

	require.NoError(t, v.DeleteArrow(context.Background(), "github.com/u/r@v1"))

	rows, err := v.SearchArrows(context.Background(), IndexQuery{Text: "chrom", Limit: 10})
	require.NoError(t, err)
	assert.Len(t, rows, 1, "removing an arrow does not mean Quiver never saw it")
}

func TestVault_ForgetArrow_RemovesEveryRef(t *testing.T) {
	dir := t.TempDir()
	v, err := New(filepath.Join(dir, "vault"), filepath.Join(dir, "ns"), 24*time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	meta := IndexMeta{Arrow: domain.ArrowMeta{Name: "Chromium"}}
	for _, ns := range []domain.Namespace{"github.com/u/r@v1", "github.com/u/r@v2"} {
		require.NoError(t, v.PutArrow(context.Background(), ns, ManifestFile{
			Content: []byte("x"), Filename: "ARROW.md", Meta: &meta,
		}))
	}

	require.NoError(t, v.ForgetArrow(context.Background(), "github.com/u/r@v1"))

	rows, err := v.SearchArrows(context.Background(), IndexQuery{Text: "chrom", Limit: 10})
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestVault_FindStars(
	t *testing.T,
) {
	v := newTestVault(t)
	require.NoError(t, v.PutArrow(context.Background(), "github.com/u/r@v1", ManifestFile{
		Content:  []byte("x"),
		Filename: "ARROW.md",
		Meta:     &IndexMeta{Arrow: domain.ArrowMeta{Name: "Chromium"}, Stars: 42},
	}))

	got, err := v.FindStars(context.Background(), "github.com/u/r@v2")

	require.NoError(t, err)
	assert.Equal(t, new(42), got)
}

func TestVault_FindStars_AfterClose(
	t *testing.T,
) {
	v := newTestVault(t)
	require.NoError(t, v.Close())

	got, err := v.FindStars(context.Background(), "github.com/u/r")

	require.ErrorIs(t, err, ErrClosed)
	assert.Nil(t, got)
}

func TestVault_ForgetArrow_InvalidNamespace(t *testing.T) {
	v := newTestVault(t)

	err := v.ForgetArrow(context.Background(), domain.Namespace(""))

	assert.ErrorIs(t, err, ErrInvalidNamespace)
}

func TestVault_SearchArrows_Error(t *testing.T) {
	v := newTestVault(t)
	require.NoError(t, v.(*store).idx.db.Exec(`DROP TABLE vault_arrows_fts`).Error)

	got, err := v.SearchArrows(context.Background(), IndexQuery{Text: "chrom", Limit: 10})
	require.Error(t, err)
	assert.Nil(t, got)
}

// ─── Close ───────────────────────────────────────────────────────────────────

// The index is a SQLite file the vault opened and nobody else owns. POSIX
// unlinks an open file happily, so a handle left behind is invisible on macOS
// and Linux and only fails on Windows, where the OS refuses to remove a file
// still open. Asserting the handle itself is dead is what makes the ownership
// verifiable on any platform.
func TestVault_Close_ReleasesTheDatabaseHandle(t *testing.T) {
	v := newTestVault(t)
	s := v.(*store)

	require.NoError(t, v.Close())

	assert.Error(t, s.idx.db.Exec(`SELECT 1`).Error)
	sqlDB, err := s.idx.db.DB()
	require.NoError(t, err)
	assert.Zero(t, sqlDB.Stats().OpenConnections)
}

func TestVault_Close_Twice_IsANoOp(t *testing.T) {
	v := newTestVault(t)

	require.NoError(t, v.Close())

	assert.NoError(t, v.Close(),
		"the daemon and a failed construction can both reach the same vault")
}

func TestVault_Close_ThenSearchArrows_ReturnsErrClosed(t *testing.T) {
	v := newTestVault(t)
	require.NoError(t, v.Close())

	rows, err := v.SearchArrows(context.Background(), IndexQuery{Text: "chrom", Limit: 10})

	assert.ErrorIs(t, err, ErrClosed)
	assert.Nil(t, rows)
}

func TestVault_Close_ThenForgetArrow_ReturnsErrClosed(t *testing.T) {
	v := newTestVault(t)
	require.NoError(t, v.Close())

	err := v.ForgetArrow(context.Background(), "github.com/u/r@v1")

	assert.ErrorIs(t, err, ErrClosed)
}

func TestVault_Close_ThenPutArrow_ReturnsErrClosed(t *testing.T) {
	v := newTestVault(t)
	require.NoError(t, v.Close())

	meta := IndexMeta{Arrow: domain.ArrowMeta{Name: "Chromium"}}
	err := v.PutArrow(context.Background(), "github.com/u/r@v1", ManifestFile{
		Content: []byte("x"), Filename: "ARROW.md", Meta: &meta,
	})

	assert.ErrorIs(t, err, ErrClosed)
}

// A manifest with no Meta never touches the index, so caching one after Close
// still works — the bytes are files, not rows.
func TestVault_Close_ThenPutUnindexedArrow_Succeeds(t *testing.T) {
	v := newTestVault(t)
	require.NoError(t, v.Close())

	assert.NoError(t, v.PutArrow(context.Background(), "github.com/u/r@v1", testManifest))
}

func TestUsage_MeasuresTheArrowsOwnFolder(
	t *testing.T,
) {
	now := time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC)
	v, err := NewWithClock(t.TempDir(), t.TempDir(), time.Hour, func() time.Time { return now })
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	fillWorkDir(t, v, "github.com/user/repo@stable", 100)
	fillWorkDir(t, v, "github.com/user/repo@nightly", 7000)

	got, err := v.Usage(context.Background(), "github.com/user/repo@stable")

	require.NoError(t, err)
	assert.Equal(t, diskusage.Usage{Bytes: 100, Files: 1, MeasuredAt: now}, got)
}

func fillWorkDir(
	t *testing.T,
	v Vault,
	ns domain.Namespace,
	bytes int,
) {
	t.Helper()
	dir, err := v.WorkDir(context.Background(), ns)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app"), make([]byte, bytes), 0o600))
}

func TestUsage_CountsWhatTheArrowMovedOut(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/user/repo@stable")
	app, asked := t.TempDir(), ""
	require.NoError(t, os.WriteFile(filepath.Join(app, "program"), make([]byte, 5000), 0o600))
	v, err := New(t.TempDir(), t.TempDir(), time.Hour, func(
		_ context.Context,
		workDir string,
	) ([]string, error) {
		asked = workDir
		return []string{app}, nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	fillWorkDir(t, v, ns, 100)
	folder, err := v.WorkDir(context.Background(), ns)
	require.NoError(t, err)

	got, err := v.Usage(context.Background(), ns)

	require.NoError(t, err)
	assert.Equal(t, diskusage.Usage{Bytes: 5100, Files: 2, MeasuredAt: got.MeasuredAt}, got)
	assert.Equal(t, folder, asked)
}

func TestUsage_IsDatedWhenTheCountBegan(
	t *testing.T,
) {
	begun := time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC)
	written := func() {}
	v, err := NewWithClock(t.TempDir(), t.TempDir(), time.Hour, func() time.Time {
		written()
		return begun
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	written = func() { fillWorkDir(t, v, "github.com/user/repo@stable", 100) }

	got, err := v.Usage(context.Background(), "github.com/user/repo@stable")

	require.NoError(t, err)
	assert.Equal(t, diskusage.Usage{Bytes: 100, Files: 1, MeasuredAt: begun}, got)
}

func TestUsage_AFolderThatWasNeverMadeStaysUnmade(
	t *testing.T,
) {
	folders := t.TempDir()
	v, err := New(t.TempDir(), folders, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	got, err := v.Usage(context.Background(), mocks.Namespace())

	require.NoError(t, err)
	assert.Zero(t, got.Bytes)
	assert.Zero(t, got.Files)
	entries, err := os.ReadDir(folders)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestUsage_IsRefused(
	t *testing.T,
) {
	left, leave := context.WithCancel(context.Background())
	leave()
	testCases := []struct {
		name string
		ctx  context.Context
		ns   domain.Namespace
		want error
	}{
		{name: "a namespace that climbs out", ctx: context.Background(), ns: "../../../etc/passwd", want: ErrInvalidNamespace},
		{name: "nobody waits any more", ctx: left, ns: mocks.Namespace(), want: context.Canceled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newTestVault(t).Usage(tc.ctx, tc.ns)

			require.ErrorIs(t, err, tc.want)
		})
	}
}

const (
	movedFrom = domain.Namespace("github.com/user/app@stable")
	movedTo   = domain.Namespace("github.com/user/app@nightly")
)

func newMovingVault(
	t *testing.T,
) (v Vault, namespaces string) {
	t.Helper()
	namespaces = t.TempDir()
	v, err := New(t.TempDir(), namespaces, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	return v, namespaces
}

func keep(
	t *testing.T,
	v Vault,
	ns domain.Namespace,
	content string,
) {
	t.Helper()
	dir, err := v.WorkDir(t.Context(), ns)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "saves"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "saves", "one"), []byte(content), 0o600))
}

func kept(
	t *testing.T,
	v Vault,
	ns domain.Namespace,
) string {
	t.Helper()
	dir, err := v.WorkDir(t.Context(), ns)
	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(dir, "saves", "one"))
	require.NoError(t, err)
	return string(content)
}

func TestMoveWorkDir_TakesTheFilesAlong(
	t *testing.T,
) {
	v, namespaces := newMovingVault(t)
	keep(t, v, movedFrom, "mine")
	_, err := v.WorkDir(t.Context(), movedTo)
	require.NoError(t, err)

	require.NoError(t, v.MoveWorkDir(t.Context(), movedFrom, movedTo))
	require.NoError(t, v.MoveWorkDir(t.Context(), movedFrom, movedTo))
	require.NoError(t, v.DeleteWorkDir(t.Context(), movedFrom))

	assert.Equal(t, "mine", kept(t, v, movedTo))
	assert.NoDirExists(t, filepath.Join(namespaces, "github.com", "user", "app@stable"))
}

func TestMoveWorkDir_ASelectorWithASlash_FromTheOldLayout(
	t *testing.T,
) {
	v, namespaces := newMovingVault(t)
	nested := filepath.Join(namespaces, "github.com", "user", "app@feature", "x", "saves")
	require.NoError(t, os.MkdirAll(nested, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(nested, "one"), []byte("old"), 0o600))

	require.NoError(t, v.MoveWorkDir(t.Context(), "github.com/user/app@feature/x", "github.com/user/app@Feature/Y"))

	assert.Equal(t, "old", kept(t, v, "github.com/user/app@Feature/Y"))
	assert.NoDirExists(t, filepath.Join(namespaces, "github.com", "user", "app@feature"))
}

func TestMoveWorkDir_BothHaveFiles_TouchesNeither(
	t *testing.T,
) {
	v, _ := newMovingVault(t)
	keep(t, v, movedFrom, "mine")
	keep(t, v, movedTo, "other")

	require.ErrorIs(t, v.MoveWorkDir(t.Context(), movedFrom, movedTo), ErrWorkDirCollision)

	assert.Equal(t, "mine", kept(t, v, movedFrom))
	assert.Equal(t, "other", kept(t, v, movedTo))
}

func TestMoveWorkDir_NothingToMove_LeavesTheOtherAlone(
	t *testing.T,
) {
	v, _ := newMovingVault(t)
	keep(t, v, movedTo, "other")

	require.NoError(t, v.MoveWorkDir(t.Context(), movedFrom, movedTo))
	require.NoError(t, v.MoveWorkDir(t.Context(), movedTo, movedTo))

	assert.Equal(t, "other", kept(t, v, movedTo))
}

func TestMoveWorkDir_InvalidNamespace(
	t *testing.T,
) {
	v, _ := newMovingVault(t)

	require.ErrorIs(t, v.MoveWorkDir(t.Context(), "nonsense", movedTo), ErrInvalidNamespace)
	require.ErrorIs(t, v.MoveWorkDir(t.Context(), movedFrom, "nonsense"), ErrInvalidNamespace)
	require.ErrorIs(t, v.MoveWorkDir(t.Context(), "../../../x@v1", movedTo), ErrInvalidNamespace)
	require.ErrorIs(t, v.MoveWorkDir(t.Context(), movedFrom, "../../../x@v1"), ErrInvalidNamespace)
}

func TestMoveWorkDir_StoppedWhileLooking_MovesNothing(
	t *testing.T,
) {
	v, _ := newMovingVault(t)
	keep(t, v, movedFrom, "mine")
	ctx, stop := context.WithCancel(t.Context())
	stop()

	require.ErrorIs(t, v.MoveWorkDir(ctx, movedFrom, movedTo), context.Canceled)

	assert.Equal(t, "mine", kept(t, v, movedFrom))
}

const testProgram = "QUIVER_TEST_PROGRAM"

func TestMoveWorkDir_AProgramUsesTheFolder(
	t *testing.T,
) {
	if os.Getenv(testProgram) != "" {
		_, _ = os.Stdout.WriteString("started\n")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	testCases := []struct {
		name          string
		isInTheFolder bool
	}{
		{name: "it was only started from there"},
		{name: "the folder is its current directory", isInTheFolder: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			v, _ := newMovingVault(t)
			keep(t, v, movedFrom, "mine")
			folder, err := v.WorkDir(t.Context(), movedFrom)
			require.NoError(t, err)
			workingIn := t.TempDir()
			if tc.isInTheFolder {
				workingIn = folder
			}
			end := startedFrom(t, folder, workingIn)

			moved := v.MoveWorkDir(t.Context(), movedFrom, movedTo)

			if tc.isInTheFolder && runtime.GOOS == "windows" {
				require.ErrorIs(t, moved, ErrWorkDirHeld)
				require.Equal(t, "mine", kept(t, v, movedFrom))
				end()
				moved = v.MoveWorkDir(t.Context(), movedFrom, movedTo)
			}
			require.NoError(t, moved)
			assert.Equal(t, "mine", kept(t, v, movedTo))
			end()
		})
	}
}

func startedFrom(
	t *testing.T,
	folder string,
	workingIn string,
) (end func()) {
	t.Helper()
	itself, err := os.ReadFile(os.Args[0])
	require.NoError(t, err)
	path := filepath.Join(folder, "program.exe")
	require.NoError(t, os.WriteFile(path, itself, 0o700))
	program := exec.Command(path, "-test.run", "^TestMoveWorkDir_AProgramUsesTheFolder$")
	program.Dir = workingIn
	program.Env = append(os.Environ(), testProgram+"=1")
	stdin, err := program.StdinPipe()
	require.NoError(t, err)
	stdout, err := program.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, program.Start())
	end = sync.OnceFunc(func() {
		_ = stdin.Close()
		_, _ = io.Copy(io.Discard, stdout)
		_ = program.Wait()
	})
	t.Cleanup(end)
	_, err = io.ReadFull(stdout, make([]byte, len("started")))
	require.NoError(t, err)
	return end
}
