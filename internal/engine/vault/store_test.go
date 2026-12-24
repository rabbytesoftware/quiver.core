package vault

import (
	"context"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

func assertWindowsSafe(
	t *testing.T,
	base string,
	path string,
) {
	t.Helper()
	rel, err := filepath.Rel(base, path)
	require.NoError(t, err)
	require.False(t, strings.HasPrefix(rel, ".."), "path %q escapes %q", path, base)
	for _, component := range strings.Split(filepath.ToSlash(rel), "/") {
		assert.NotContains(t, component, "*")
		assert.False(t, strings.ContainsAny(component, `<>:"|?*\`), "reserved character in %q", component)
		assert.False(t, strings.HasSuffix(component, ".") || strings.HasSuffix(component, " "),
			"trailing dot or space in %q", component)
	}
}

func TestVault_SelectorIdentity_PathsAreWindowsSafe(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ns   domain.Namespace
	}{
		{name: "wildcard", ns: "github.com/u/r@v1.*"},
		{name: "colon", ns: "github.com/u/r@a:b"},
		{name: "branch with dot dot", ns: "github.com/u/r@x/../../../../y"},
		{name: "leading slash", ns: "github.com/u/r@/abs"},
		{name: "dot dot", ns: "github.com/u/r@.."},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			v := openVault(t, t.TempDir())
			s := v.(*store)
			vaultDir, nsDir := s.vaultPath, s.namespacesPath

			dir, err := v.WorkDir(context.Background(), tc.ns)
			require.NoError(t, err)
			assert.DirExists(t, dir)
			assertWindowsSafe(t, nsDir, dir)

			require.NoError(t, v.PutArrow(context.Background(), tc.ns, testManifest))
			assertWindowsSafe(t, vaultDir, s.metaFilePath(tc.ns))
			assertWindowsSafe(t, vaultDir, s.manifestFilePath(tc.ns, testManifest.Filename))

			got, err := v.GetArrow(context.Background(), tc.ns)
			require.NoError(t, err)
			assert.Equal(t, testManifest.Content, got.Content)

			versions, err := v.ListVersions(context.Background(), tc.ns.BareNamespace())
			require.NoError(t, err)
			assert.Equal(t, []string{tc.ns.Ref()}, versions)

			require.NoError(t, v.DeleteWorkDir(context.Background(), tc.ns, rowsOf()))
			assert.NoDirExists(t, dir)
			assert.DirExists(t, nsDir)
		})
	}
}

func TestVault_OrdinaryIdentity_WorkDirLayoutUnchanged(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ns   domain.Namespace
	}{
		{name: "tag", ns: "github.com/u/r@v1.2.0"},
		{name: "rolling tag", ns: "github.com/u/r@nightly"},
		{name: "bare", ns: "github.com/u/r"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			nsDir := t.TempDir()

			dir, err := openVault(t, nsDir).WorkDir(context.Background(), tc.ns)
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(nsDir, filepath.FromSlash(string(tc.ns))), dir)
		})
	}
}

func TestVault_BareNamespaceClimbingOut_Rejected(
	t *testing.T,
) {
	v := newTestVault(t)
	ns := domain.Namespace("../../x@v1")

	_, err := v.WorkDir(context.Background(), ns)
	require.ErrorIs(t, err, ErrInvalidNamespace)
	require.ErrorIs(t, v.DeleteWorkDir(context.Background(), ns, rowsOf()), ErrInvalidNamespace)
	require.ErrorIs(t, v.PutArrow(context.Background(), ns, testManifest), ErrInvalidNamespace)
}

func TestVault_LegacyWorkDir_StillUsed(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		ns     domain.Namespace
		legacy string
	}{
		{name: "branch with slash", ns: "github.com/u/r@feat/x", legacy: "github.com/u/r@feat/x"},
		{name: "upper case tag", ns: "github.com/u/r@Nightly", legacy: "github.com/u/r@Nightly"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			nsDir := t.TempDir()
			legacy := filepath.Join(nsDir, filepath.FromSlash(tc.legacy))
			require.NoError(t, os.MkdirAll(legacy, 0o700))

			dir, err := openVault(t, nsDir, tc.ns).WorkDir(context.Background(), tc.ns)
			require.NoError(t, err)
			assert.Equal(t, legacy, dir)
		})
	}
}

func TestVault_NewWorkDir_IsOneFlatSegment(
	t *testing.T,
) {
	nsDir := t.TempDir()
	v, err := New(t.TempDir(), nsDir, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	dir, err := v.WorkDir(context.Background(), "github.com/u/r@feat/x")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(nsDir, "github.com", "u", "r@feat%2Fx"), dir)
}

func TestVault_LegacyWorkDir_CaseFoldedSiblingIsNotAdopted(
	t *testing.T,
) {
	nsDir := t.TempDir()
	v, err := New(t.TempDir(), nsDir, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	lower, err := v.WorkDir(context.Background(), "github.com/u/r@nightly")
	require.NoError(t, err)

	upper, err := v.WorkDir(context.Background(), "github.com/u/r@Nightly")
	require.NoError(t, err)
	assert.False(t, strings.EqualFold(lower, upper))
}

func TestVault_BareNamespaceClimbingOut_LegacyLayoutRejected(
	t *testing.T,
) {
	v := newTestVault(t)
	_, err := v.WorkDir(context.Background(), "../../x@A/b")
	require.ErrorIs(t, err, ErrInvalidNamespace)
}

func caseInsensitive(
	t *testing.T,
	dir string,
) bool {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Probe"), nil, 0o600))
	_, err := os.Stat(filepath.Join(dir, "probe"))
	require.NoError(t, os.Remove(filepath.Join(dir, "Probe")))
	return err == nil
}

func TestVault_CaseFoldedLegacyDirectory_IsNeverShared(
	t *testing.T,
) {
	nsDir := t.TempDir()
	if !caseInsensitive(t, nsDir) {
		t.Skip("the filesystem tells the two spellings apart")
	}
	v := openVault(t, nsDir)
	legacy := filepath.Join(nsDir, "github.com", "u", "r@V1.0")
	require.NoError(t, os.MkdirAll(legacy, 0o700))

	upper, err := v.WorkDir(context.Background(), "github.com/u/r@V1.0")
	require.NoError(t, err)
	assert.Equal(t, legacy, upper, "V1.0 keeps its own legacy workdir")

	_, err = v.WorkDir(context.Background(), "github.com/u/r@v1.0")
	require.ErrorIs(t, err, ErrWorkDirCollision)

	require.NoError(t, v.DeleteWorkDir(context.Background(), "github.com/u/r@v1.0", rowsOf()),
		"removing the identity that owns no directory must succeed")
	assert.DirExists(t, legacy, "and must leave the other identity's files alone")
}

func TestVault_RawLegacyWorkDir_StillUsed(
	t *testing.T,
) {
	if goruntime.GOOS == "windows" {
		t.Skip("windows could never hold the raw selector")
	}
	nsDir := t.TempDir()
	v, err := New(t.TempDir(), nsDir, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	raw := filepath.Join(nsDir, "github.com", "u", "r@v1.*")
	require.NoError(t, os.MkdirAll(raw, 0o700))

	dir, err := v.WorkDir(context.Background(), "github.com/u/r@v1.*")

	require.NoError(t, err)
	assert.Equal(t, raw, dir)
}

func TestVault_IdentitySegment_FitsWindowsPaths(
	t *testing.T,
) {
	nsDir := t.TempDir()
	v, err := New(t.TempDir(), nsDir, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	s := v.(*store)

	long := domain.Namespace("github.com/u/r@release-" + strings.Repeat("x", 120))
	dir, err := v.WorkDir(context.Background(), long)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(filepath.Base(dir)), 96)
	assert.LessOrEqual(t, len(filepath.Base(s.metaFilePath(long))), 96+len(metaSuffix))

	short := domain.Namespace("github.com/u/r@release-2026-09-27.1")
	dir, err = v.WorkDir(context.Background(), short)
	require.NoError(t, err)
	assert.Equal(t, "r@release-2026-09-27.1", filepath.Base(dir), "a plain ref keeps its spelling")
}

func TestIdentities_DifferingOnlyByCaseShareDisk(
	t *testing.T,
) {
	s := newTestStore(t)
	upper := domain.Namespace("github.com/u/crowbar@Nightly")
	lower := domain.Namespace("github.com/u/crowbar@nightly")

	upperDir, err := s.namespacePath(upper)
	require.NoError(t, err)
	lowerDir, err := s.namespacePath(lower)
	require.NoError(t, err)
	assert.False(t, strings.EqualFold(upperDir, lowerDir),
		"two identities must never map to workdirs a case-insensitive filesystem treats as one: %s vs %s", upperDir, lowerDir)
	assert.False(t, strings.EqualFold(s.manifestFilePath(upper, "ARROW.md"), s.manifestFilePath(lower, "ARROW.md")),
		"two identities must never share a manifest cache file on a case-insensitive filesystem")
}

func TestIdentities_GlobAndItsEscapeStayApart(
	t *testing.T,
) {
	s := newTestStore(t)
	glob := domain.Namespace("github.com/u/crowbar@v1.*")
	literal := domain.Namespace("github.com/u/crowbar@v1.%2A")

	globDir, err := s.namespacePath(glob)
	require.NoError(t, err)
	literalDir, err := s.namespacePath(literal)
	require.NoError(t, err)
	assert.NotEqual(t, globDir, literalDir)
	assert.NotEqual(t, s.manifestFilePath(glob, "ARROW.md"), s.manifestFilePath(literal, "ARROW.md"))
	assert.Equal(t, glob, pathsafe.NamespaceOf(strings.TrimPrefix(filepath.ToSlash(globDir), filepath.ToSlash(s.namespacesPath)+"/")))
	assert.Equal(t, literal, pathsafe.NamespaceOf(strings.TrimPrefix(filepath.ToSlash(literalDir), filepath.ToSlash(s.namespacesPath)+"/")))
}

func TestPutArrow_LongSelectorIsCachable(
	t *testing.T,
) {
	v := newTestVault(t)
	ns := domain.Namespace("github.com/u/crowbar@release-" + strings.Repeat("x", 240))

	err := v.PutArrow(context.Background(), ns, ManifestFile{Content: []byte("# m"), Filename: "ARROW.md"})
	assert.NoError(t, err, "a 248-character tag is a legal git ref")
}

func TestWorkDirPath_NamesTheFolderTheRunWillHave(
	t *testing.T,
) {
	tests := []struct {
		name string
		row  domain.Namespace
		want string
	}{
		{name: "its usual one", row: betaRow, want: "r@beta"},
		{name: "another arrow has the usual one", row: stableRow, want: "r@stable~2"},
		{name: "a branch with a slash", row: innerRow, want: "r@release%2F1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			workDirWithSave(t, v, stableRow)
			require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow, rowsOf()))

			named, err := v.WorkDirPath(t.Context(), tt.row)
			require.NoError(t, err)
			assert.NoDirExists(t, named)
			made, err := openVault(t, nsDir).WorkDir(ctx, tt.row)

			require.NoError(t, err)
			assert.Equal(t, filepath.Join(nsDir, "github.com", "u", tt.want), named)
			assert.Equal(t, named, made)
		})
	}
}
