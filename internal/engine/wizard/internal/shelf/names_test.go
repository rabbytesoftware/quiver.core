package shelf

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

type nameCase struct {
	name     string
	goos     string
	file     string
	expose   domain.Expose
	location func(f *fixture) string
}

func namesOfEachKind() []nameCase {
	desktop := func(path string) domain.Expose {
		return domain.Expose{Desktop: []domain.ExposeEntry{{Name: "Tool", Path: path}}}
	}
	return []nameCase{
		{"a command", "linux", "tool", cliExpose("tool", "tool"), func(f *fixture) string { return filepath.Join(f.Bin, "tool") }},
		{"an app on macOS", "darwin", "Tool.app/Contents/MacOS/tool", desktop("Tool.app"), func(f *fixture) string { return filepath.Join(f.Apps[0], "Tool.app") }},
		{"a shortcut", "windows", "Tool.exe", desktop("Tool.exe"), func(f *fixture) string {
			return filepath.Join(lnkDir(filepath.Join(f.UserHome, "AppData", "Roaming")), "Tool.lnk")
		}},
	}
}

func (f *fixture) installing(
	t *testing.T,
	ns domain.Namespace,
	tc nameCase,
) (workdir string) {
	t.Helper()
	workdir = f.Workdir(t, ns)
	mocks.WriteFile(t, filepath.Join(workdir, tc.file), ns.String(), 0o755)
	return workdir
}

func (f *fixture) apply(
	t *testing.T,
	ns domain.Namespace,
	tc nameCase,
) Applied {
	t.Helper()
	applied, err := f.shelf.Apply(t.Context(), ns, f.Workdir(t, ns), tc.expose, domain.ArrowMedia{})
	require.NoError(t, err)
	return applied
}

func contentOf(
	t *testing.T,
	tc nameCase,
	location string,
) string {
	t.Helper()
	if tc.goos == "windows" {
		content, err := os.ReadFile(readShortcut(t, location).Target)
		require.NoError(t, err)
		return string(content)
	}
	if tc.goos == "darwin" {
		location = filepath.Join(location, "Contents", "MacOS", "tool")
	}
	content, err := os.ReadFile(location)
	require.NoError(t, err)
	return string(content)
}

func TestShelf_ANameThatIsYieldedCanBeTakenAndComesBack(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	for _, tc := range namesOfEachKind() {
		t.Run(tc.name, func(t *testing.T) { checkTakenOver(t, tc) })
	}
}

func checkTakenOver(
	t *testing.T,
	tc nameCase,
) {
	t.Helper()
	f := newFixture(t, tc.goos)
	owner := f.installing(t, mocks.NsA, tc)
	taker := f.installing(t, mocks.NsB, tc)
	f.apply(t, mocks.NsA, tc)
	require.Len(t, f.apply(t, mocks.NsB, tc).Refused, 1)

	require.NoError(t, f.shelf.Yield(t.Context(), owner))
	require.Empty(t, f.apply(t, mocks.NsB, tc).Refused)
	assert.Equal(t, mocks.NsB.String(), contentOf(t, tc, tc.location(f)))

	require.ErrorIs(t, f.shelf.Regain(t.Context(), owner, nil), ErrNameTaken)
	assert.Equal(t, mocks.NsB.String(), contentOf(t, tc, tc.location(f)))

	require.NoError(t, f.shelf.Regain(t.Context(), owner, []string{taker}))
	assert.Equal(t, mocks.NsA.String(), contentOf(t, tc, tc.location(f)))
	require.NoError(t, f.shelf.Yield(t.Context(), owner))
	require.NoError(t, f.shelf.Regain(t.Context(), taker, nil))
	assert.Equal(t, mocks.NsB.String(), contentOf(t, tc, tc.location(f)))
}

func TestShelf_ANameNobodyTookComesBack(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	for _, tc := range namesOfEachKind() {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, tc.goos)
			owner := f.installing(t, mocks.NsA, tc)
			f.apply(t, mocks.NsA, tc)

			require.NoError(t, f.shelf.Yield(t.Context(), owner))
			require.NoError(t, f.shelf.Yield(t.Context(), owner))
			assert.NoFileExists(t, tc.location(f))
			require.NoError(t, f.shelf.Regain(t.Context(), owner, nil))
			require.NoError(t, f.shelf.Regain(t.Context(), owner, nil))

			assert.Equal(t, mocks.NsA.String(), contentOf(t, tc, tc.location(f)))
		})
	}
}

func TestShelf_ANameAnotherVersionTookComesBack(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	for _, tc := range namesOfEachKind() {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, tc.goos)
			owner := f.installing(t, mocks.NsA, tc)
			newer := f.installing(t, mocks.NsA2, tc)
			f.apply(t, mocks.NsA, tc)

			require.NoError(t, f.shelf.Yield(t.Context(), owner))
			require.Empty(t, f.apply(t, mocks.NsA2, tc).Refused)
			require.NoError(t, f.shelf.Regain(t.Context(), owner, []string{newer}))
			require.NoError(t, f.shelf.Remove(t.Context(), newer))

			assert.Equal(t, mocks.NsA.String(), contentOf(t, tc, tc.location(f)))
		})
	}
}

func TestShelf_AFolderOnTheWindowsPathMakesWayAndComesBack(
	t *testing.T,
) {
	f := newFixture(t, "windows")
	tc := nameCase{file: "bin/tool.exe", expose: cliExpose("tool", "bin/tool.exe")}
	owner, taker := f.installing(t, mocks.NsA, tc), f.installing(t, mocks.NsB, tc)
	f.apply(t, mocks.NsA, tc)

	require.NoError(t, f.shelf.Yield(t.Context(), owner))
	f.apply(t, mocks.NsB, tc)
	assert.NotContains(t, f.userPath(), filepath.Join(owner, "bin"))
	require.NoError(t, f.shelf.Regain(t.Context(), owner, []string{taker}))
	assert.Contains(t, f.userPath(), filepath.Join(owner, "bin"))
	assert.NotContains(t, f.userPath(), filepath.Join(taker, "bin"))

	require.NoError(t, f.shelf.Yield(t.Context(), owner))
	require.NoError(t, f.shelf.Regain(t.Context(), taker, nil))
	assert.Contains(t, f.userPath(), filepath.Join(taker, "bin"))
	assert.NotContains(t, f.userPath(), filepath.Join(owner, "bin"))
}

func TestShelf_WhatWasSetAsideGoesWithItsOwner(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	tc := namesOfEachKind()[0]
	f := newFixture(t, tc.goos)
	owner := f.installing(t, mocks.NsA, tc)
	f.apply(t, mocks.NsA, tc)
	require.NoError(t, f.shelf.Yield(t.Context(), owner))
	require.DirExists(t, filepath.Join(owner, ".quiver-yielded"))

	require.NoError(t, f.shelf.Remove(t.Context(), owner))

	assert.NoDirExists(t, filepath.Join(owner, ".quiver-yielded"))
	require.NoError(t, f.shelf.Regain(t.Context(), owner, nil))
	assert.NoFileExists(t, tc.location(f))
}

func TestShelf_NamesOfAFolderThatIsNobodys(
	t *testing.T,
) {
	f := newFixture(t, "linux")
	broken := homeAt(filepath.Join(t.TempDir(), "file\x00"))

	require.ErrorIs(t, f.shelf.Yield(t.Context(), t.TempDir()), ErrNotAWorkdir)
	require.ErrorIs(t, f.shelf.Regain(t.Context(), t.TempDir(), nil), ErrNotAWorkdir)
	require.Error(t, broken.Yield(t.Context(), "/anywhere"))
	require.Error(t, broken.Regain(t.Context(), "/anywhere", nil))
}

func TestShelf_ACommandIntoItsAppComesAndGoesWithTheApp(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "darwin")
	inside := filepath.Join("Tool.app", "Contents", "MacOS", "tool")
	both := func(command string) domain.Expose {
		expose := desktopTool("Tool.app")
		expose.CLI = []domain.ExposeEntry{{Name: command, Path: filepath.ToSlash(inside)}}
		return expose
	}
	v1, v2 := f.Workdir(t, mocks.NsA), f.Workdir(t, mocks.NsA2)
	mocks.WriteFile(t, filepath.Join(v1, inside), mocks.NsA.String(), 0o755)
	mocks.WriteFile(t, filepath.Join(v2, inside), mocks.NsA2.String(), 0o755)
	applied(t, f, mocks.NsA, both("one"))
	require.NoError(t, f.shelf.Yield(t.Context(), v1))
	applied(t, f, mocks.NsA2, both("two"))

	require.ErrorIs(t, f.shelf.Regain(t.Context(), v1, nil), ErrNameTaken)
	assert.Equal(t, map[string]string{"two": mocks.NsA2.String()}, commandsOf(t, f))

	require.NoError(t, f.shelf.Regain(t.Context(), v1, []string{v2}))
	assert.Equal(t, map[string]string{"one": mocks.NsA.String()}, commandsOf(t, f))

	require.NoError(t, f.shelf.Yield(t.Context(), v1))
	require.NoError(t, f.shelf.Regain(t.Context(), v2, nil))
	assert.Equal(t, map[string]string{"two": mocks.NsA2.String()}, commandsOf(t, f))
}

func commandsOf(
	t *testing.T,
	f *fixture,
) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(f.Bin)
	require.NoError(t, err)
	found := make(map[string]string, len(entries))
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(f.Bin, entry.Name()))
		require.NoError(t, err)
		found[entry.Name()] = string(content)
	}
	return found
}
