package sighting_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/sighting"
)

func program(
	t *testing.T,
	name string,
) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o700))
	return path
}

func TestSighting_ByTheFileItWasPlacedAs(
	t *testing.T,
) {
	placed, sameName := program(t, "blender"), program(t, "blender")
	other := program(t, "other")
	morning := time.Date(2026, time.December, 23, 9, 0, 0, 0, time.UTC)
	noon := morning.Add(3 * time.Hour)
	first := runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: 40}, StartedAt: morning, Path: placed}
	second := runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: 12}, StartedAt: noon, Path: placed}
	twin := runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: 41}, StartedAt: morning, Path: placed}
	elsewhere := runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: 7}, StartedAt: morning, Path: sameName}
	gone := runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: 8}, StartedAt: morning, Path: filepath.Join(t.TempDir(), "blender")}
	testCases := []struct {
		name    string
		running []runtime.Entry
		placed  []string
		want    runtime.Entry
		ok      bool
	}{
		{"only an app of the same name in another folder", []runtime.Entry{elsewhere, gone}, []string{placed}, runtime.Entry{}, false},
		{"the one that was placed", []runtime.Entry{elsewhere, first}, []string{placed}, first, true},
		{"the oldest of two", []runtime.Entry{second, first}, []string{placed}, first, true},
		{"the lowest number of two as old", []runtime.Entry{twin, first}, []string{placed}, first, true},
		{"any of the arrow's programs", []runtime.Entry{second}, []string{other, placed}, second, true},
		{"a program that isn't installed any more", []runtime.Entry{gone}, []string{gone.Path}, runtime.Entry{}, false},
		{"nothing to look for", []runtime.Entry{first}, nil, runtime.Entry{}, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			got, ok := sighting.Sighting(tc.running, tc.placed)

			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSighting_ThroughALink_IsTheSameProgram(
	t *testing.T,
) {
	placed := program(t, "tool-1.2")
	link := filepath.Join(t.TempDir(), "tool")
	if err := os.Symlink(placed, link); err != nil {
		t.Skipf("this system doesn't let the test make a link: %v", err)
	}
	running := runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: 40}, Path: placed}

	got, ok := sighting.Sighting([]runtime.Entry{running}, []string{link})

	assert.True(t, ok)
	assert.Equal(t, running, got)
}

func TestIsFrom_OnlyAProgramThatWasPlaced(
	t *testing.T,
) {
	placed, sameName := program(t, "blender"), program(t, "blender")

	assert.True(t, sighting.IsFrom(runtime.Entry{Path: placed}, []string{sameName, placed}))
	assert.False(t, sighting.IsFrom(runtime.Entry{Path: placed}, []string{sameName}))
	assert.False(t, sighting.IsFrom(runtime.Entry{Path: placed}, nil))
}

func placesIn(
	known map[int][]string,
) func(
	pid int,
) []string {
	return func(
		pid int,
	) []string {
		return known[pid]
	}
}

func TestBelongs_ItsFolderOrAnyOfItsPrograms(
	t *testing.T,
) {
	folder := t.TempDir()
	own := []string{filepath.Join(folder, "arrow"), filepath.Join(folder, "app")}
	program := func(
		pid int,
		path string,
	) runtime.Entry {
		return runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: pid}, Path: path}
	}
	shell, server := program(1, filepath.Join(folder, "sh")), program(2, filepath.Join(own[1], "server"))
	tests := map[string]struct {
		programs []runtime.Entry
		places   map[int][]string
		want     bool
	}{
		"it works in the arrow's folder":     {[]runtime.Entry{shell}, map[int][]string{1: {own[0]}}, true},
		"it works below it":                  {[]runtime.Entry{shell}, map[int][]string{1: {filepath.Join(own[0], "bin")}}, true},
		"it runs a script of the arrow":      {[]runtime.Entry{shell}, map[int][]string{1: {folder, filepath.Join(own[1], "x.py")}}, true},
		"one it started runs a script of it": {[]runtime.Entry{shell, program(3, "")}, map[int][]string{3: {filepath.Join(own[1], "x.py")}}, true},
		"it started the arrow's program":     {[]runtime.Entry{shell, server}, nil, true},
		"a folder of a similar name":         {[]runtime.Entry{shell}, map[int][]string{1: {own[0] + "s"}}, false},
		"another process is in the folder":   {[]runtime.Entry{shell}, map[int][]string{2: {own[0]}}, false},
		"nothing is known":                   {[]runtime.Entry{{}}, nil, false},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, sighting.Belongs(tc.programs, placesIn(tc.places), own))
		})
	}
}

func TestBelongs_AnArgumentThroughALink_IsTheSamePlace(
	t *testing.T,
) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	own, link := filepath.Join(folder, "arrow"), filepath.Join(folder, "link")
	require.NoError(t, os.Mkdir(own, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(own, "server.py"), nil, 0o600))
	if err := os.Symlink(own, link); err != nil {
		t.Skipf("this system makes no links: %v", err)
	}
	places := placesIn(map[int][]string{1: {filepath.Join(link, "server.py")}})
	python := runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: 1}, Path: "/usr/bin/python3"}

	assert.True(t, sighting.Belongs([]runtime.Entry{python}, places, []string{own}))
}
