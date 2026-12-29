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
			got, ok := sighting.Sighting(tc.running, tc.placed, nil)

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

	got, ok := sighting.Sighting([]runtime.Entry{running}, []string{link}, nil)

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

func TestSighting_WhatItRunsFromWasReplaced_IsStillTheApp(
	t *testing.T,
) {
	placed := program(t, "blender")
	former := filepath.Join(t.TempDir(), "Blender.app.quiver-old")
	morning := time.Date(2026, time.December, 23, 9, 0, 0, 0, time.UTC)
	entry := func(
		pid int,
		path string,
	) runtime.Entry {
		return runtime.Entry{ProcessID: domainRuntime.ProcessID{PID: pid}, StartedAt: morning.Add(time.Duration(pid) * time.Minute), Path: path}
	}
	fresh, gone := entry(9, placed), entry(3, placed+" (deleted)")
	aside := entry(4, filepath.Join(former, "Contents", "MacOS", "blender"))
	namedSo := entry(2, program(t, "blender (deleted)"))
	folder := filepath.Dir(placed)
	folderAside := entry(5, filepath.Join(filepath.Dir(folder), "."+filepath.Base(folder)+".quiver-old", "blender"))
	folderGone := entry(6, folderAside.Path+" (deleted)")
	elsewhere := entry(1, filepath.Join(t.TempDir(), "blender (deleted)"))
	testCases := []struct {
		name    string
		running []runtime.Entry
		former  []string
		want    runtime.Entry
		ok      bool
	}{
		{"its file was replaced", []runtime.Entry{elsewhere, namedSo, gone}, nil, gone, true},
		{"its folder was moved aside", []runtime.Entry{elsewhere, folderAside}, nil, folderAside, true},
		{"its folder was moved aside and removed", []runtime.Entry{elsewhere, folderGone}, nil, folderGone, true},
		{"its app was moved aside", []runtime.Entry{elsewhere, aside}, []string{former}, aside, true},
		{"the old one and the new one run", []runtime.Entry{fresh, aside}, []string{former}, aside, true},
		{"nobody runs from what was moved aside", []runtime.Entry{fresh}, []string{former}, fresh, true},
		{"what runs from elsewhere", []runtime.Entry{elsewhere, namedSo}, []string{former}, runtime.Entry{}, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			got, ok := sighting.Sighting(tc.running, []string{placed}, tc.former)

			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestInside_ByWhereTheyWereStarted(
	t *testing.T,
) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	below, itself := runtime.Entry{Path: filepath.Join(folder, "bin", "tool")}, runtime.Entry{Path: folder}
	beside, nowhere := runtime.Entry{Path: folder + "x"}, runtime.Entry{}

	assert.Equal(t, []runtime.Entry{below, itself}, sighting.Inside([]runtime.Entry{below, beside, itself, nowhere}, []string{folder}))
	assert.Empty(t, sighting.Inside([]runtime.Entry{below}, nil))
}
