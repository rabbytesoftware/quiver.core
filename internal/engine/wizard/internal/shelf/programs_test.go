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

func TestShelf_Programs_InTheFolderOfTheArrow(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "linux")
	wd := f.Workdir(t, mocks.NsA)
	for _, name := range []string{"tool", "second", "real"} {
		mocks.WriteFile(t, filepath.Join(wd, name), "x", 0o755)
	}
	tool := domain.ExposeEntry{Name: "Tool", Path: "tool"}
	second := domain.ExposeEntry{Name: "Second", Path: "second"}
	named := func(
		entry domain.ExposeEntry,
		process string,
	) domain.ExposeEntry {
		entry.Process = process
		return entry
	}
	testCases := []struct {
		name    string
		desktop []domain.ExposeEntry
		want    []string
	}{
		{"the app", []domain.ExposeEntry{tool}, []string{filepath.Join(wd, "tool")}},
		{"another program is named", []domain.ExposeEntry{named(tool, "${WORKDIR}/real")}, []string{filepath.Join(wd, "real")}},
		{"a second app is only known by name", []domain.ExposeEntry{tool, second}, []string{filepath.Join(wd, "tool")}},
		{"a second app that is named", []domain.ExposeEntry{tool, named(second, "${WORKDIR}/second")}, []string{filepath.Join(wd, "tool"), filepath.Join(wd, "second")}},
		{"the named program isn't there yet", []domain.ExposeEntry{named(tool, "${WORKDIR}/later")}, []string{filepath.Join(wd, "later")}},
		{"the named program is outside", []domain.ExposeEntry{named(tool, "/bin/sh")}, nil},
		{"no desktop app", nil, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			_, err := f.shelf.Apply(t.Context(), mocks.NsA, wd, domain.Expose{Desktop: tc.desktop}, domain.ArrowMedia{})
			require.NoError(t, err)

			assert.Equal(t, tc.want, f.shelf.Programs(t.Context(), wd, tc.desktop))
		})
	}
}

func TestShelf_Programs_BundleThatWasMoved_IsLookedForWhereItIs(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "darwin")
	wd := f.Workdir(t, mocks.NsA)
	mocks.WriteBundle(t, filepath.Join(wd, "Tool.app"), "v1")
	mocks.WriteFile(t, filepath.Join(wd, "Tool.app", "Contents", "MacOS", "Tool"), "x", 0o755)
	entry := domain.ExposeEntry{Name: "Tool", Path: "${WORKDIR}/Tool.app"}
	_, err := f.shelf.Apply(t.Context(), mocks.NsA, wd, domain.Expose{Desktop: []domain.ExposeEntry{entry}}, domain.ArrowMedia{})
	require.NoError(t, err)
	placed := filepath.Join(f.Apps[0], "Tool.app", "Contents")
	testCases := []struct {
		name    string
		process string
		want    []string
	}{
		{"the app", "", []string{filepath.Join(placed, "MacOS", "Tool")}},
		{"another program in it", "${WORKDIR}/Tool.app/Contents/Helpers/real", []string{filepath.Join(placed, "Helpers", "real")}},
		{"a program beside it", "${WORKDIR}/other", []string{filepath.Join(wd, "other")}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			named := entry
			named.Process = tc.process

			assert.Equal(t, tc.want, f.shelf.Programs(t.Context(), wd, []domain.ExposeEntry{named}))
		})
	}
}

func TestShelf_Programs_NothingInstalled_IsEmpty(
	t *testing.T,
) {
	f := newFixture(t, "linux")
	desktop := []domain.ExposeEntry{{Name: "Tool", Path: "tool"}}

	assert.Empty(t, f.shelf.Programs(t.Context(), f.Workdir(t, mocks.NsA), desktop))
	assert.Empty(t, f.shelf.Programs(t.Context(), t.TempDir(), desktop))
}

func TestShelf_Programs_NothingToFind(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "darwin")
	wd := f.Workdir(t, mocks.NsA)
	require.NoError(t, os.MkdirAll(filepath.Join(wd, "Empty.app", "Contents", "MacOS"), 0o755))
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	empty := domain.ExposeEntry{Name: "Empty", Path: "${WORKDIR}/Empty.app"}
	_, err := f.shelf.Apply(t.Context(), mocks.NsA, wd, domain.Expose{Desktop: []domain.ExposeEntry{empty}}, domain.ArrowMedia{})
	require.NoError(t, err)

	assert.Empty(t, f.shelf.Programs(t.Context(), wd, []domain.ExposeEntry{empty}))
	assert.Empty(t, homeAt(file).Programs(t.Context(), wd, []domain.ExposeEntry{empty}))
}
