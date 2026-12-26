package shelf

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

func desktopTool(
	path string,
) domain.Expose {
	return domain.Expose{Desktop: []domain.ExposeEntry{{Name: "Tool", Path: path}}}
}

func applied(
	t *testing.T,
	f *fixture,
	ns domain.Namespace,
	expose domain.Expose,
) Applied {
	t.Helper()
	done, err := f.shelf.Apply(t.Context(), ns, f.Workdir(t, ns), expose, domain.ArrowMedia{})
	require.NoError(t, err)
	return done
}

func whereItsProgramIs(
	t *testing.T,
	root string,
	ns domain.Namespace,
) (found []string) {
	t.Helper()
	require.NoError(t, filepath.WalkDir(root, func(
		path string,
		entry fs.DirEntry,
		err error,
	) error {
		if err != nil || entry.Name() != "tool" || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if string(content) == ns.String() {
			found = append(found, path)
		}
		return err
	}))
	return found
}

func TestApply_ItsAppIsSetAsideAndTheUpdateBringsNone_TheAppIsKept(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	inside := filepath.Join("Contents", "MacOS", "tool")
	tests := map[string]struct {
		bundle string
		path   string
		taker  domain.Namespace
		isHome bool
	}{
		"nobody holds the name":                    {"Tool.app", "Tool.app", "", false},
		"nobody holds the name, found by itself":   {"Tool.app", domain.ExposeAuto, "", false},
		"nobody holds the name, in a folder":       {"dist/Tool.app", "dist/Tool.app", "", false},
		"another version holds it":                 {"Tool.app", "Tool.app", mocks.NsA2, false},
		"another version holds it, found":          {"Tool.app", domain.ExposeAuto, mocks.NsA2, false},
		"somebody else holds it":                   {"Tool.app", "Tool.app", mocks.NsB, true},
		"somebody else holds it, found by itself":  {"Tool.app", domain.ExposeAuto, mocks.NsB, true},
		"somebody else holds it, in its own place": {"dist/Tool.app", "dist/Tool.app", mocks.NsB, true},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			f := newFixture(t, "darwin")
			workdir := f.Workdir(t, mocks.NsA)
			mocks.WriteFile(t, filepath.Join(workdir, tc.bundle, inside), mocks.NsA.String(), 0o755)
			applied(t, f, mocks.NsA, desktopTool(tc.path))
			require.NoError(t, f.shelf.Yield(t.Context(), workdir))
			takeTheName(t, f, tc.taker)

			applied(t, f, mocks.NsA, desktopTool(tc.path))

			want := filepath.Join(f.Apps[0], "Tool.app", inside)
			if tc.isHome {
				want = filepath.Join(workdir, tc.bundle, inside)
			}
			assert.Equal(t, []string{want}, whereItsProgramIs(t, filepath.Dir(f.UserHome), mocks.NsA))
		})
	}
}

func takeTheName(
	t *testing.T,
	f *fixture,
	taker domain.Namespace,
) {
	t.Helper()
	if taker == "" {
		return
	}
	mocks.WriteFile(t, filepath.Join(f.Workdir(t, taker), "Tool.app", "Contents", "MacOS", "tool"), taker.String(), 0o755)
	require.Empty(t, applied(t, f, taker, desktopTool("Tool.app")).Refused)
}

func TestApply_TheUpdateBringsANewApp_TheOneSetAsideGoes(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "darwin")
	workdir := f.Workdir(t, mocks.NsA)
	mocks.WriteFile(t, filepath.Join(workdir, "Tool.app", "Contents", "MacOS", "tool"), mocks.NsA.String(), 0o755)
	applied(t, f, mocks.NsA, desktopTool(domain.ExposeAuto))
	require.NoError(t, f.shelf.Yield(t.Context(), workdir))
	mocks.WriteFile(t, filepath.Join(workdir, "dist", "Tool.app", "Contents", "MacOS", "tool"), "new", 0o755)

	applied(t, f, mocks.NsA, desktopTool(domain.ExposeAuto))

	assert.Empty(t, whereItsProgramIs(t, filepath.Dir(f.UserHome), mocks.NsA))
	assert.Equal(t, "new", contentOf(t, nameCase{goos: "darwin"}, filepath.Join(f.Apps[0], "Tool.app")))
}

func TestApply_ItsAppCannotBeBroughtHome_StaysAside(
	t *testing.T,
) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "darwin")
	workdir := f.Workdir(t, mocks.NsA)
	mocks.WriteFile(t, filepath.Join(workdir, "Tool.app", "Contents", "MacOS", "tool"), mocks.NsA.String(), 0o755)
	applied(t, f, mocks.NsA, desktopTool("Tool.app"))
	require.NoError(t, f.shelf.Yield(t.Context(), workdir))
	f.shelf.host.Rename = func(
		string,
		string,
	) error {
		return assert.AnError
	}

	_, err := f.shelf.Apply(t.Context(), mocks.NsA, workdir, desktopTool("Tool.app"), domain.ArrowMedia{})

	require.ErrorIs(t, err, assert.AnError)
	assert.Len(t, whereItsProgramIs(t, workdir, mocks.NsA), 1)
}
