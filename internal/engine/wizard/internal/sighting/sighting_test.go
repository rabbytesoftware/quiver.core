package sighting_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	first := runtime.Program{PID: 40, StartedAt: morning, Path: placed}
	second := runtime.Program{PID: 12, StartedAt: noon, Path: placed}
	twin := runtime.Program{PID: 41, StartedAt: morning, Path: placed}
	elsewhere := runtime.Program{PID: 7, StartedAt: morning, Path: sameName}
	gone := runtime.Program{PID: 8, StartedAt: morning, Path: filepath.Join(t.TempDir(), "blender")}
	testCases := []struct {
		name    string
		running []runtime.Program
		placed  []string
		want    runtime.Program
		ok      bool
	}{
		{"only an app of the same name in another folder", []runtime.Program{elsewhere, gone}, []string{placed}, runtime.Program{}, false},
		{"the one that was placed", []runtime.Program{elsewhere, first}, []string{placed}, first, true},
		{"the oldest of two", []runtime.Program{second, first}, []string{placed}, first, true},
		{"the lowest number of two as old", []runtime.Program{twin, first}, []string{placed}, first, true},
		{"any of the arrow's programs", []runtime.Program{second}, []string{other, placed}, second, true},
		{"a program that isn't installed any more", []runtime.Program{gone}, []string{gone.Path}, runtime.Program{}, false},
		{"nothing to look for", []runtime.Program{first}, nil, runtime.Program{}, false},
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
	running := runtime.Program{PID: 40, Path: placed}

	got, ok := sighting.Sighting([]runtime.Program{running}, []string{link})

	assert.True(t, ok)
	assert.Equal(t, running, got)
}
