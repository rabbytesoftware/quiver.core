package shelf

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

func TestShelf_AppEntry_FollowsTheDesktopEntryApplyPlaced(t *testing.T) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "linux")
	wd := f.Workdir(t, mocks.NsA)
	mocks.WriteFile(t, filepath.Join(wd, "Tool.AppImage"), "x", 0o755)
	mocks.WriteFile(t, filepath.Join(wd, "cli"), "x", 0o755)
	ctx := context.Background()

	_, err := f.shelf.Apply(ctx, mocks.NsA, wd, cliExpose("cli", "cli"), domain.ArrowMedia{})
	require.NoError(t, err)
	_, err = f.shelf.AppEntry(ctx, wd)
	assert.ErrorIs(t, err, ErrNoApp, "a CLI-only arrow has no app to start")

	desktop := domain.Expose{Desktop: []domain.ExposeEntry{{Name: "Tool", Path: "Tool.AppImage"}}}
	_, err = f.shelf.Apply(ctx, mocks.NsA, wd, desktop, domain.ArrowMedia{})
	require.NoError(t, err)
	got, err := f.shelf.AppEntry(ctx, wd)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(wd, "Tool.AppImage"), got)

	_, err = f.shelf.Apply(ctx, mocks.NsA, wd, cliExpose("cli", "cli"), domain.ArrowMedia{})
	require.NoError(t, err)
	_, err = f.shelf.AppEntry(ctx, wd)
	assert.ErrorIs(t, err, ErrNoApp, "an update that drops the desktop entry drops the app")
}

func TestShelf_AppEntry_RejectsWhatCannotBeStarted(t *testing.T) {
	mocks.RequireUnixHost(t)
	f := newFixture(t, "linux")
	wd := f.Workdir(t, mocks.NsA)
	ctx := context.Background()
	record := func(target string) {
		mocks.WriteFile(t, filepath.Join(wd, appMarker), target+"\n", 0o600)
	}

	record(wd)
	_, err := f.shelf.AppEntry(ctx, wd)
	assert.ErrorIs(t, err, ErrNoApp, "a directory")

	plain := filepath.Join(wd, "plain")
	mocks.WriteFile(t, plain, "x", 0o644)
	record(plain)
	_, err = f.shelf.AppEntry(ctx, wd)
	assert.ErrorIs(t, err, ErrNoApp, "no exec bit")

	record(filepath.Join(wd, "..", "..", "escape"))
	_, err = f.shelf.AppEntry(ctx, wd)
	assert.ErrorIs(t, err, ErrNoApp, "outside the arrow")

	record(filepath.Join(wd, "gone"))
	_, err = f.shelf.AppEntry(ctx, wd)
	assert.ErrorIs(t, err, ErrNoApp, "missing")
}

func TestBundleExecutable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Tool.app", "Contents", "MacOS")
	mocks.WriteFile(t, filepath.Join(dir, "Helper"), "x", 0o755)
	bundle := filepath.Dir(filepath.Dir(dir))

	_, err := bundleExecutable(bundle)
	assert.NoError(t, err, "a single executable is the app")

	mocks.WriteFile(t, filepath.Join(dir, "Other"), "x", 0o755)
	_, err = bundleExecutable(bundle)
	assert.Error(t, err, "two executables with none named like the bundle are ambiguous")

	mocks.WriteFile(t, filepath.Join(dir, "Tool"), "x", 0o755)
	got, err := bundleExecutable(bundle)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "Tool"), got, "the executable named like the bundle wins")
}

func TestShelf_AppEntry_StartsTheArrowsCopyWhenTheAppExistsUnmanaged(t *testing.T) {
	f := newFixture(t, "darwin")
	wd := f.Workdir(t, mocks.NsA)
	mocks.WriteBundle(t, filepath.Join(wd, "Tool.app"), "v1")
	mocks.WriteFile(t, filepath.Join(wd, "Tool.app", "Contents", "MacOS", "Tool"), "x", 0o755)
	existing := filepath.Join(f.Apps[0], "Tool.app")
	mocks.WriteBundle(t, existing, "user install")
	expose := domain.Expose{Desktop: []domain.ExposeEntry{{Name: "Tool", Path: domain.ExposeAuto}}}
	ctx := context.Background()

	got, err := f.shelf.Apply(ctx, mocks.NsA, wd, expose, domain.ArrowMedia{})
	require.NoError(t, err)
	require.Len(t, got.Refused, 1)
	assert.Equal(t, models.ReasonUnmanaged, got.Refused[0].Reason)

	app, err := f.shelf.AppEntry(ctx, wd)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(wd, "Tool.app", "Contents", "MacOS", "Tool"), app)

	require.NoError(t, f.shelf.Remove(ctx, wd))
	assert.Equal(t, "user install", mocks.ReadBundleVersion(t, existing), "an app Quiver never owned is left intact")
}

// A Fletcher arrow names its entries after the repository (PrismLauncher) while
// the bundle in the zip is Prism Launcher.app. Whether the recorded apps are
// the real bundle alone or, as the unpacker once recorded, the bundle plus the
// stub in the zip's __MACOSX directory, the app is found, placed and startable.
func TestShelf_AppEntry_DarwinBundleNamedWithASpace(t *testing.T) {
	mocks.RequireUnixHost(t)
	testCases := []struct {
		name   string
		record []domain.PortableApp
	}{
		{name: "the real bundle only", record: []domain.PortableApp{
			{Name: "Prism Launcher", Entry: "PrismLauncher/Prism Launcher.app"},
		}},
		{name: "the real bundle and the __MACOSX stub", record: []domain.PortableApp{
			{Name: "Prism Launcher", Entry: "PrismLauncher/Prism Launcher.app"},
			{Name: "Prism Launcher", Entry: "PrismLauncher/__MACOSX/Prism Launcher.app"},
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, "darwin")
			wd := f.Workdir(t, mocks.NsA)
			bundle := filepath.Join(wd, "PrismLauncher", "Prism Launcher.app")
			mocks.WriteFile(t, filepath.Join(bundle, "Contents", "MacOS", "prismlauncher"), "x", 0o755)
			mocks.WriteFile(t, filepath.Join(wd, "PrismLauncher", "__MACOSX", "Prism Launcher.app", "Contents", "._Info.plist"), "fork", 0o644)
			mocks.WriteRecord(t, wd, tc.record...)
			expose := domain.Expose{Desktop: []domain.ExposeEntry{{Name: "PrismLauncher", Path: domain.ExposeAuto}}}
			ctx := context.Background()

			got, err := f.shelf.Apply(ctx, mocks.NsA, wd, expose, domain.ArrowMedia{})

			require.NoError(t, err)
			assert.Empty(t, got.Refused)
			require.Len(t, got.Entries, 1, "the app must be exposed, not skipped as ambiguous")
			exe, err := f.shelf.AppEntry(ctx, wd)
			require.NoError(t, err, "Start looks the app up through the marker Apply wrote")
			assert.Equal(t, filepath.Join(got.Entries[0].Location, "Contents", "MacOS", "prismlauncher"), exe)
		})
	}
}

func TestShelf_OwnApp_TheBundleOfAnotherVersion_IsNotOurs(
	t *testing.T,
) {
	f := newFixture(t, "darwin")
	ctx := context.Background()
	expose := domain.Expose{Desktop: []domain.ExposeEntry{{Name: "Tool", Path: "Tool.app"}}}
	place := func(ns domain.Namespace) string {
		wd := f.Workdir(t, ns)
		mocks.WriteBundle(t, filepath.Join(wd, "Tool.app"), "v1")
		mocks.WriteFile(t, filepath.Join(wd, "Tool.app", "Contents", "MacOS", "Tool"), "x", 0o755)
		_, err := f.shelf.Apply(ctx, ns, wd, expose, domain.ArrowMedia{})
		require.NoError(t, err)
		return wd
	}
	replaced := place(mocks.NsA)
	replacing := place(mocks.NsA.BareNamespace().WithRef("another"))

	app, err := f.shelf.OwnApp(ctx, replacing)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(f.Apps[0], "Tool.app", "Contents", "MacOS", "Tool"), app)
	_, err = f.shelf.OwnApp(ctx, replaced)
	assert.ErrorIs(t, err, ErrNoApp)
	_, err = f.shelf.OwnApp(ctx, t.TempDir())
	assert.ErrorIs(t, err, ErrNotAWorkdir)
}

func (f *fixture) install(
	t *testing.T,
	ns domain.Namespace,
	names ...string,
) string {
	t.Helper()
	wd := f.Workdir(t, ns)
	expose := domain.Expose{}
	for _, name := range names {
		mocks.WriteBundle(t, filepath.Join(wd, name+".app"), "v1")
		expose.Desktop = append(expose.Desktop, domain.ExposeEntry{Name: name, Path: name + ".app"})
	}
	_, err := f.shelf.Apply(context.Background(), ns, wd, expose, domain.ArrowMedia{})
	require.NoError(t, err)
	return wd
}

func TestShelf_MovedApps(
	t *testing.T,
) {
	inApplications := func(
		f *fixture,
		name string,
	) string {
		return filepath.Join(f.Apps[0], name+".app")
	}
	testCases := []struct {
		name      string
		installed []string
		since     func(
			t *testing.T,
			f *fixture,
		)
		want []string
	}{
		{name: "an arrow without an app"},
		{name: "the app that was moved", installed: []string{"Tool"}, want: []string{"Tool"}},
		{name: "every app that was moved", installed: []string{"Editor", "Tool"}, want: []string{"Editor", "Tool"}},
		{
			name:      "an app removed by hand",
			installed: []string{"Editor", "Tool"},
			since: func(
				t *testing.T,
				f *fixture,
			) {
				require.NoError(t, os.RemoveAll(inApplications(f, "Tool")))
			},
			want: []string{"Editor"},
		},
		{
			name:      "an app another version took over",
			installed: []string{"Tool"},
			since: func(
				t *testing.T,
				f *fixture,
			) {
				f.install(t, mocks.NsA2, "Tool")
			},
		},
		{
			name:      "an app that is another arrow's now",
			installed: []string{"Tool"},
			since: func(
				t *testing.T,
				f *fixture,
			) {
				require.NoError(t, os.RemoveAll(inApplications(f, "Tool")))
				f.install(t, mocks.NsB, "Tool")
			},
		},
		{
			name:      "a copy the person put there instead",
			installed: []string{"Tool"},
			since: func(
				t *testing.T,
				f *fixture,
			) {
				require.NoError(t, os.RemoveAll(inApplications(f, "Tool")))
				mocks.WriteBundle(t, inApplications(f, "Tool"), "their own")
			},
		},
		{
			name:      "a link put in its place",
			installed: []string{"Tool"},
			since: func(
				t *testing.T,
				f *fixture,
			) {
				mocks.RequireUnixHost(t)
				elsewhere := filepath.Join(t.TempDir(), "Tool.app")
				require.NoError(t, os.Rename(inApplications(f, "Tool"), elsewhere))
				require.NoError(t, os.Symlink(elsewhere, inApplications(f, "Tool")))
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, "darwin")
			wd := f.install(t, mocks.NsA, tc.installed...)
			if tc.since != nil {
				tc.since(t, f)
			}

			got, err := f.shelf.MovedApps(context.Background(), wd)

			require.NoError(t, err)
			want := []string{}
			for _, name := range tc.want {
				want = append(want, inApplications(f, name))
			}
			assert.ElementsMatch(t, want, got)
		})
	}
}

func TestShelf_MovedApps_AVendorsProgramIsNotMoved(
	t *testing.T,
) {
	f := newFixture(t, "windows")
	f.Env["PROGRAMFILES"] = t.TempDir()
	mocks.WriteFile(t, filepath.Join(f.Env["PROGRAMFILES"], "vendor.exe"), "x", 0o755)
	wd := f.Workdir(t, mocks.NsA)
	applied, err := f.shelf.Apply(context.Background(), mocks.NsA, wd, desktopExpose("${PROGRAMFILES}/vendor.exe"), domain.ArrowMedia{})
	require.NoError(t, err)
	require.Len(t, applied.Entries, 1)

	got, err := f.shelf.MovedApps(context.Background(), wd)

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestShelf_MovedApps_AFolderOfNoArrowHasNone(
	t *testing.T,
) {
	f := newFixture(t, "darwin")
	mocks.WriteBundle(t, filepath.Join(f.Apps[0], "Untagged.app"), "their own")

	got, err := f.shelf.MovedApps(context.Background(), t.TempDir())

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestShelf_MovedApps_Errors(
	t *testing.T,
) {
	file := filepath.Join(t.TempDir(), "file")
	mocks.WriteFile(t, file, "", 0o600)
	unlistable := newFixture(t, "darwin")
	unlistable.shelf.host.AppsDirs = []string{mocks.Unlistable(t)}

	_, noLayout := homeAt(file).MovedApps(context.Background(), file)
	_, noList := unlistable.shelf.MovedApps(context.Background(), unlistable.Workdir(t, mocks.NsA))

	assert.Error(t, noLayout)
	assert.Error(t, noList)
}

func TestShelf_AfterASwitch_TheAppIsStillFoundWithoutAWriteIntoIt(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		since func(
			t *testing.T,
			f *fixture,
		)
	}{
		{name: "the old name is gone", since: func(
			*testing.T,
			*fixture,
		) {
		}},
		{name: "the old name was added again", since: func(
			t *testing.T,
			f *fixture,
		) {
			f.Workdir(t, mocks.NsA)
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mocks.RequireUnixHost(t)
			ctx := context.Background()
			f := newFixture(t, "darwin")
			before := f.install(t, mocks.NsA, "Editor", "Tool")
			editor, app := filepath.Join(f.Apps[0], "Editor.app"), filepath.Join(f.Apps[0], "Tool.app")
			mocks.WriteFile(t, filepath.Join(editor, "Contents", "MacOS", "Editor"), "x", 0o755)
			mocks.WriteFile(t, filepath.Join(app, "Contents", "MacOS", "Tool"), "x", 0o755)
			after := f.Workdir(t, mocks.NsA2)
			require.NoError(t, os.Remove(after))
			require.NoError(t, os.Rename(before, after))
			f.Tagger.WriteErr = errors.New("operation not permitted")

			placed, err := f.shelf.Apply(ctx, mocks.NsA2, after, domain.Expose{
				Desktop: []domain.ExposeEntry{{Name: "Editor", Path: "Editor.app"}, {Name: "Tool", Path: "Tool.app"}},
				CLI:     []domain.ExposeEntry{{Name: "tool", Path: "Tool.app/Contents/MacOS/Tool"}},
			}, domain.ArrowMedia{})
			require.NoError(t, err)
			tc.since(t, f)

			assert.Empty(t, placed.Refused)
			moved, err := f.shelf.MovedApps(ctx, after)
			require.NoError(t, err)
			assert.Equal(t, []string{editor, app}, moved)
			opened, err := f.shelf.OwnApp(ctx, after)
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(editor, "Contents", "MacOS", "Editor"), opened)
			require.NoError(t, f.shelf.Remove(ctx, after))
			assert.NoDirExists(t, editor)
			assert.NoDirExists(t, app)
			_, err = os.Lstat(filepath.Join(f.Bin, "tool"))
			assert.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

func TestShelf_Remove_AVersionThatWasReplaced_LeavesTheAppsOfTheOther(
	t *testing.T,
) {
	f := newFixture(t, "darwin")
	replaced := f.install(t, mocks.NsA, "Tool")
	replacing := f.install(t, mocks.NsA2, "Other", "Tool")

	require.NoError(t, f.shelf.Remove(context.Background(), replaced))

	moved, err := f.shelf.MovedApps(context.Background(), replacing)
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(f.Apps[0], "Other.app"), filepath.Join(f.Apps[0], "Tool.app")}, moved)
}
