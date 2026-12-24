//go:build linux

package browser

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

type desktop struct {
	home string
	data string
	bin  string
}

func newDesktop(
	t *testing.T,
) desktop {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	d := desktop{home: filepath.Join(root, "config"), data: filepath.Join(root, "data"), bin: filepath.Join(root, "bin")}
	require.NoError(t, os.MkdirAll(d.bin, 0o700))
	t.Setenv("XDG_CONFIG_HOME", d.home)
	t.Setenv("XDG_CONFIG_DIRS", filepath.Join(root, "etc"))
	t.Setenv("XDG_DATA_HOME", d.data)
	t.Setenv("XDG_DATA_DIRS", filepath.Join(root, "share"))
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	t.Setenv("PATH", d.bin+string(filepath.ListSeparator)+os.Getenv("PATH"))
	return d
}

func write(
	t *testing.T,
	path string,
	lines ...string,
) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o700))
	return path
}

func (d desktop) prefers(
	t *testing.T,
	id string,
) {
	t.Helper()
	write(t, filepath.Join(d.home, "mimeapps.list"), "[Default Applications]", pages+"="+id)
}

func (d desktop) install(
	t *testing.T,
	id string,
	lines ...string,
) string {
	t.Helper()
	return write(t, filepath.Join(d.data, "applications", id), append([]string{"[Desktop Entry]"}, lines...)...)
}

func theirsIn(
	t *testing.T,
	table fstest.MapFS,
) person {
	t.Helper()
	theirs, isKnown := findIn(table)
	require.True(t, isKnown)
	return theirs
}

func TestFindIn_ItsOwnProgramAndItsFolder(
	t *testing.T,
) {
	d := newDesktop(t)
	program := write(t, filepath.Join(d.data, "lib", "browser", "browser"), "\x7fELF")
	require.NoError(t, os.Symlink(program, filepath.Join(d.bin, "browser")))
	d.prefers(t, "browser.desktop")
	d.install(t, "browser.desktop", "Exec=env LANG=C browser --new-window %u", "[Desktop Action private]", "Exec=other")

	theirs := theirsIn(t, nil)

	assert.True(t, theirs.isIt(proclist.Entry{Path: program}))
	assert.True(t, theirs.isIt(proclist.Entry{Path: program + " (deleted)"}))
	assert.True(t, theirs.isIt(proclist.Entry{Path: filepath.Join(filepath.Dir(program), "tab")}))
	assert.False(t, theirs.isIt(proclist.Entry{Path: "/opt/app/browser"}))
	assert.False(t, theirs.isIt(proclist.Entry{}))
	assert.False(t, theirs.isCalledLike(proclist.Entry{Path: "/opt/app/browser"}), "only a script goes by its name")
}

func TestFindIn_AScriptOnThePath_GoesByItsWholeName(
	t *testing.T,
) {
	d := newDesktop(t)
	write(t, filepath.Join(d.bin, "browser"), "#!/bin/sh", "exec /usr/lib64/browser/browser")
	d.prefers(t, "browser.desktop")
	d.install(t, "browser.desktop", "Exec=browser %u")

	theirs := theirsIn(t, nil)

	assert.True(t, theirs.isCalledLike(proclist.Entry{Path: "/usr/lib64/browser/browser"}))
	assert.False(t, theirs.isCalledLike(proclist.Entry{Path: "/usr/lib64/browser/browser-bin", Name: "browser"}))
	assert.False(t, theirs.isIt(proclist.Entry{Path: "/usr/lib64/browser/browser"}))
	assert.False(t, theirs.isIt(proclist.Entry{Path: filepath.Join(d.bin, "sleep")}), "a folder on the PATH is everybody's")
}

func TestIsItsProgram_AFolderOfTheSystem_IsEverybodys(
	t *testing.T,
) {
	t.Setenv("PATH", "")
	theirs := installed{launcher: launcher{program: "/usr/lib/browser"}, shared: sharedFolders()}

	assert.True(t, theirs.isItsProgram("/usr/lib/browser"))
	assert.False(t, theirs.isItsProgram("/usr/lib/other"))
}

func TestFindIn_StartedByTheDesktop_IsToldByItsSurroundings(
	t *testing.T,
) {
	d := newDesktop(t)
	write(t, filepath.Join(d.bin, "browser"), "#!/bin/sh")
	d.prefers(t, "browser.desktop")
	file := d.install(t, "browser.desktop", "Exec=browser %u")
	surroundings := func(pid string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("A=1\x00" + launchedFile + file + "\x00" + launchedPID + pid + "\x00")}
	}

	theirs := theirsIn(t, fstest.MapFS{"7/environ": surroundings("7"), "8/environ": surroundings("7")})

	assert.True(t, theirs.isIt(entryOf(7)))
	assert.False(t, theirs.isIt(entryOf(8)), "who inherited them isn't who was started")
	assert.False(t, theirs.isIt(entryOf(9)))
}

func entryOf(
	pid int,
) proclist.Entry {
	return proclist.Entry{ProcessID: numbered(pid), Path: "/usr/bin/any" + strconv.Itoa(pid)}
}

func TestFindIn_FromAStore_IsToldByItsScope(
	t *testing.T,
) {
	tests := map[string]struct {
		line  string
		scope string
		named string
	}{
		"flatpak": {"X-Flatpak=org.some-vendor.Browser", `app-flatpak-org.some\x2dvendor.Browser-412.scope`, "org.some-vendor.Browser"},
		"snap":    {"X-SnapInstanceName=browser", "snap.browser.browser-0f3a.scope", "/snap/bin/browser"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			d := newDesktop(t)
			d.prefers(t, "browser.desktop")
			d.install(t, "browser.desktop", "Exec=/usr/bin/anything", tc.line)
			table := fstest.MapFS{
				"7/cgroup": {Data: []byte("0::/user.slice/user@1000.service/app.slice/" + tc.scope + "\n")},
				"8/cgroup": {Data: []byte("0::/user.slice/user@1000.service/app.slice/app-other-1.scope\n")},
			}

			theirs := theirsIn(t, table)

			assert.True(t, theirs.isIt(entryOf(7)))
			assert.False(t, theirs.isIt(entryOf(8)))
			assert.False(t, theirs.isIt(entryOf(9)))
			assert.False(t, theirs.isCalledLike(entryOf(9)))
			assert.True(t, theirs.isNamed(tc.named))
			assert.False(t, theirs.isNamed("anything"))
		})
	}
}

func TestFindIn_WhatItStartsIsGone_NobodyKnows(
	t *testing.T,
) {
	d := newDesktop(t)
	_, isKnown := findIn(nil)
	assert.False(t, isKnown, "no list")

	d.prefers(t, "browser.desktop")
	d.install(t, "browser.desktop", "Exec=no-such-browser %u")
	_, isKnown = findDefault()
	assert.False(t, isKnown, "no program")
}

func TestFindIn_StartedByAnInterpreter_OnlyTheCertainSignsCount(
	t *testing.T,
) {
	d := newDesktop(t)
	python := write(t, filepath.Join(d.data, "lib", "python", "python3.13"), "\x7fELF")
	require.NoError(t, os.Symlink(python, filepath.Join(d.bin, "python3")))
	d.prefers(t, "browser.desktop")
	file := d.install(t, "browser.desktop", "Exec=python3 /opt/browser/browser.py %u")
	launched := &fstest.MapFile{Data: []byte(launchedFile + file + "\x00" + launchedPID + "7\x00")}

	theirs := theirsIn(t, fstest.MapFS{"7/environ": launched})

	assert.True(t, theirs.isIt(proclist.Entry{ProcessID: numbered(7), Path: python}))
	assert.False(t, theirs.isIt(proclist.Entry{ProcessID: numbered(8), Path: python}))
	assert.False(t, theirs.isCalledLike(proclist.Entry{Path: python}))
	assert.False(t, theirs.isNamed("python3"))
}
