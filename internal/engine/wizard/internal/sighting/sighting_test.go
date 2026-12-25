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

func linked(
	t *testing.T,
	links map[string]string,
) (folder string) {
	t.Helper()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for _, name := range []string{"arrow", "arrow/bin", "elsewhere"} {
		require.NoError(t, os.Mkdir(filepath.Join(folder, name), 0o700))
	}
	for _, name := range []string{"arrow/server.py", "elsewhere/python"} {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), nil, 0o600))
	}
	for link, target := range links {
		if err := os.Symlink(filepath.Join(folder, target), filepath.Join(folder, link)); err != nil {
			t.Skipf("this system makes no links: %v", err)
		}
	}
	return folder
}

func TestBelongs_ThroughLinks_WhatIsNamedInsideOrIsInside(
	t *testing.T,
) {
	tests := map[string]struct {
		links map[string]string
		place string
		want  bool
	}{
		"a folder reached through a link":           {map[string]string{"link": "arrow"}, "link/server.py", true},
		"a file linked out of it":                   {map[string]string{"arrow/bin/python": "elsewhere/python"}, "arrow/bin/python", true},
		"a folder linked out of it":                 {map[string]string{"arrow/data": "elsewhere"}, "arrow/data/python", true},
		"both a link to it and one out of it":       {map[string]string{"link": "arrow", "arrow/data": "elsewhere"}, "link/data/python", true},
		"a file that isn't there any more":          {map[string]string{"link": "arrow"}, "link/gone.py", true},
		"a link to a folder that isn't the arrow's": {map[string]string{"link": "elsewhere"}, "link/python", false},
		"up from a folder linked into it":           {map[string]string{"link": "arrow/bin"}, "link/../server.py", true},
		"up from a folder linked out":               {map[string]string{"arrow/data": "elsewhere"}, "arrow/data/../elsewhere", false},
		"up and into a folder linked out":           {map[string]string{"arrow/venv": "elsewhere"}, "arrow/bin/../venv/python", true},
		"up from a folder linked out to nothing":    {map[string]string{"arrow/data": "elsewhere"}, "arrow/data/../gone", false},
		"up twice":                                  {nil, "arrow/bin/../bin/../server.py", true},
		"above everything":                          {nil, "../../../../../../../../../../../../../../nowhere", false},
		"up and out again":                          {nil, "arrow/../elsewhere/python", false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := linked(t, tc.links)
			inAnotherFolder := []string{folder + "/" + tc.place, filepath.Join(folder, "elsewhere")}
			python := runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: 1}, Path: "/usr/bin/python3"}

			got := sighting.Belongs([]runtime.Entry{python}, placesIn(map[int][]string{1: inAnotherFolder}), []string{filepath.Join(folder, "arrow")})

			assert.Equal(t, tc.want, got)
		})
	}
}

func TestBelongs_ItsFolderWasSavedThroughALink(
	t *testing.T,
) {
	folder := linked(t, map[string]string{"home": "arrow"})
	server := runtime.Entry{Path: filepath.Join(folder, "arrow", "server.py")}

	assert.True(t, sighting.Belongs([]runtime.Entry{server}, placesIn(nil), []string{filepath.Join(folder, "home")}))
	assert.False(t, sighting.Belongs([]runtime.Entry{server}, placesIn(nil), []string{filepath.Join(folder, "elsewhere")}))
}
