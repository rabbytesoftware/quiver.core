package vault

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *store) installedIn(
	t *testing.T,
	rel string,
) {
	t.Helper()
	dir := filepath.Join(s.namespacesPath, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tool"), []byte(rel), 0o600))
}

func (s *store) filesOf(
	t *testing.T,
) map[string]string {
	t.Helper()
	files := map[string]string{}
	require.NoError(t, filepath.WalkDir(s.namespacesPath, func(
		path string,
		entry fs.DirEntry,
		err error,
	) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		rel := strings.TrimPrefix(filepath.Dir(path), s.namespacesPath+string(filepath.Separator))
		files[filepath.ToSlash(rel)] = string(content)
		return err
	}))
	return files
}

func TestOpenedFolder(
	t *testing.T,
) {
	long := domain.Namespace("github.com/acme/tool@" + strings.Repeat("a", maxNameLen))
	testCases := []struct {
		name  string
		ns    domain.Namespace
		made  string
		where string
	}{
		{"a plain name", "github.com/acme/tool@v1", "github.com/acme/tool@v1", "github.com/acme/tool@v1"},
		{"an escaped star", "github.com/acme/tool@v1.*", "github.com/acme/tool@v1.%2A", "github.com/acme/tool@v1.%2A"},
		{"an owner in upper case", "github.com/Acme/tool@v1", "github.com/Acme/tool@v1", "github.com/Acme/tool@v1"},
		{"a tag in upper case", "github.com/acme/tool@Beta", "github.com/acme/tool@Beta", "github.com/acme/tool@Beta"},
		{"a nested branch", "github.com/acme/tool@feat/x", "github.com/acme/tool@feat/x", "github.com/acme/tool@feat/x"},
		{"a semicolon", "github.com/acme/tool@v1;x", "github.com/acme/tool@v1;x", "github.com/acme/tool@v1%3Bx"},
		{"a nested branch with a dollar sign", "github.com/acme/tool@feat/$x", "github.com/acme/tool@feat/$x", "github.com/acme/tool@feat%2F%24x"},
		{"an owner with a tilde", "git.sr.ht/~acme/tool@v1", "git.sr.ht/~acme/tool@v1", "git.sr.ht/%7Eacme/tool@v1"},
		{"a name with a space", "github.com/acme/my tool", "github.com/acme/my tool", "github.com/acme/my%20tool"},
		{"a long selector", long, olderIdentityDir(long), identityDir(long)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestStore(t)
			s.installedIn(t, tc.made)

			first, err := s.openedFolder(tc.ns)
			require.NoError(t, err)
			again, err := s.openedFolder(tc.ns)
			require.NoError(t, err)

			assert.Equal(t, filepath.Join(s.namespacesPath, filepath.FromSlash(tc.where)), first)
			assert.Equal(t, first, again)
			assert.Equal(t, map[string]string{tc.where: tc.made}, s.filesOf(t))
		})
	}
}

func TestOpenedFolder_OneThatExistsIsNeverReplaced(
	t *testing.T,
) {
	s := newTestStore(t)
	s.installedIn(t, "github.com/acme/tool@v1;x")
	s.installedIn(t, "github.com/acme/tool@v1%3Bx")
	want := s.filesOf(t)

	folder, err := s.openedFolder("github.com/acme/tool@v1;x")
	require.NoError(t, err)

	assert.Equal(t, "tool@v1%3Bx", filepath.Base(folder))
	assert.Equal(t, want, s.filesOf(t))
	_, err = s.renamed("github.com/acme/tool@v1;x", "github.com/acme/tool@v1%3Bx")
	require.ErrorIs(t, err, ErrWorkDirCollision)
	assert.Equal(t, want, s.filesOf(t))
}

func TestOpenedFolder_OneThatCannotBeRenamedIsNotHandedOut(
	t *testing.T,
) {
	s := newTestStore(t)
	s.installedIn(t, "git.sr.ht/~acme/tool@v1")
	require.NoError(t, os.WriteFile(filepath.Join(s.namespacesPath, "git.sr.ht", "%7Eacme"), nil, 0o600))

	folder, err := s.openedFolder("git.sr.ht/~acme/tool@v1")

	require.Error(t, err)
	assert.Empty(t, folder)
}

func TestOpenedFolder_ACollectionIsFoundBesideTheNewFolderOfItsArrow(
	t *testing.T,
) {
	s := newTestStore(t)
	const collection = domain.Namespace("github.com/Acme/tools")
	old := filepath.Join(s.namespacesPath, "github.com", "Acme", "tools")
	require.NoError(t, os.MkdirAll(old, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(old, quiverFilename), []byte("{}"), 0o600))
	_, err := s.WorkDir(t.Context(), "github.com/Acme/tools/one@v1")
	require.NoError(t, err)

	folder, err := s.openedFolder(collection)

	require.NoError(t, err)
	assert.Equal(t, old, folder)
}

func TestOpenedFolder_ANameThatLooksLikeAnotherOnesIsNotShared(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		one   domain.Namespace
		other domain.Namespace
	}{
		{"in the selector", "github.com/acme/tool@xA", "github.com/acme/tool@x%41"},
		{"in the owner", "github.com/Acme/tool@v1", "github.com/%41cme/tool@v1"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestStore(t)
			one, err := s.WorkDir(t.Context(), tc.one)
			require.NoError(t, err)

			other, err := s.WorkDir(t.Context(), tc.other)

			require.NoError(t, err)
			assert.NotEqual(t, one, other)
		})
	}
}

func TestRenamed_WhatCannotBeRenamed(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		rel     string
		current string
		want    error
	}{
		{"a folder that isn't there", "github.com/acme/a b", "github.com/acme/a%20b", fs.ErrNotExist},
		{"a folder outside", "../a b", "github.com/acme/a%20b", ErrInvalidNamespace},
		{"a name outside", "github.com/acme/a b", "../a%20b", ErrInvalidNamespace},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newTestStore(t).renamed(tc.rel, tc.current)

			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestOpenedFolder_IsRenamedOnceForEverybody(
	t *testing.T,
) {
	s := newTestStore(t)
	s.installedIn(t, "github.com/acme/tool@v1;x")
	opened := make(chan string, 8)
	for range cap(opened) {
		go func() {
			folder, _ := s.openedFolder("github.com/acme/tool@v1;x")
			opened <- folder
		}()
	}

	for range cap(opened) {
		assert.Equal(t, filepath.Join(s.namespacesPath, "github.com", "acme", "tool@v1%3Bx"), <-opened)
	}
	assert.Equal(t, map[string]string{"github.com/acme/tool@v1%3Bx": "github.com/acme/tool@v1;x"}, s.filesOf(t))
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
			v, err := New(t.TempDir(), nsDir, time.Hour)
			require.NoError(t, err)
			t.Cleanup(func() { _ = v.Close() })
			legacy := filepath.Join(nsDir, filepath.FromSlash(tc.legacy))
			require.NoError(t, os.MkdirAll(legacy, 0o700))

			dir, err := v.WorkDir(context.Background(), tc.ns)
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
	v, err := New(t.TempDir(), nsDir, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	legacy := filepath.Join(nsDir, "github.com", "u", "r@V1.0")
	require.NoError(t, os.MkdirAll(legacy, 0o700))

	upper, err := v.WorkDir(context.Background(), "github.com/u/r@V1.0")
	require.NoError(t, err)
	assert.Equal(t, legacy, upper, "V1.0 keeps its own legacy workdir")

	_, err = v.WorkDir(context.Background(), "github.com/u/r@v1.0")
	require.ErrorIs(t, err, ErrWorkDirCollision)

	require.NoError(t, v.DeleteWorkDir(context.Background(), "github.com/u/r@v1.0"),
		"removing the identity that owns no directory must succeed")
	assert.DirExists(t, legacy, "and must leave the other identity's files alone")
}
