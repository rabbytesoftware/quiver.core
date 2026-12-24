package strategies

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type size struct {
	bytes int64
	files int
}

type checkedContext struct {
	context.Context
	checks  int
	onCheck func(check int)
}

func (c *checkedContext) Err() error {
	c.checks++
	c.onCheck(c.checks)
	return c.Context.Err()
}

func writeFiles(
	t *testing.T,
	root string,
	files map[string]int,
) {
	t.Helper()
	for name, bytes := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("x", bytes)), 0o600))
	}
}

func link(
	t *testing.T,
	target string,
	path string,
) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("links are not available here: %v", err)
	}
}

func linkSize(
	t *testing.T,
	path string,
) int64 {
	t.Helper()
	info, err := os.Lstat(path)
	require.NoError(t, err)
	return info.Size()
}

func measure(
	t *testing.T,
	ctx context.Context,
	path string,
) size {
	t.Helper()
	bytes, files, err := Footprint(ctx, path)
	require.NoError(t, err)
	return size{bytes: bytes, files: files}
}

func TestFootprint_AddsUpEveryFile(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		files map[string]int
		want  size
	}{
		{name: "an empty folder"},
		{name: "one file", files: map[string]int{"app": 10}, want: size{bytes: 10, files: 1}},
		{name: "an empty file counts", files: map[string]int{"lock": 0}, want: size{files: 1}},
		{
			name:  "nested folders and hidden files",
			files: map[string]int{"app": 10, ".cache/a": 5, "data/saves/deep/slot1": 100, "data/saves/slot2": 1},
			want:  size{bytes: 116, files: 4},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, tc.files)

			assert.Equal(t, tc.want, measure(t, context.Background(), root))
		})
	}
}

func TestFootprint_ALinkCountsAsItself(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		target func(root, outside string) string
	}{
		{name: "to a file beside it", target: func(root, _ string) string { return filepath.Join(root, "app") }},
		{name: "to a folder outside", target: func(_, outside string) string { return outside }},
		{name: "to a file outside", target: func(_, outside string) string { return filepath.Join(outside, "big") }},
		{name: "up to the folder it is in", target: func(root, _ string) string { return root }},
		{name: "up and out", target: func(string, string) string { return filepath.Join("..", "..") }},
		{name: "to nothing", target: func(root, _ string) string { return filepath.Join(root, "gone") }},
		{name: "to itself", target: func(string, string) string { return "link" }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			writeFiles(t, root, map[string]int{"app": 10})
			writeFiles(t, outside, map[string]int{"big": 5000})
			path := filepath.Join(root, "link")
			link(t, tc.target(root, outside), path)

			assert.Equal(t, size{bytes: 10 + linkSize(t, path), files: 2}, measure(t, context.Background(), root))
		})
	}
}

func TestFootprint_LinksInACircleEnd(
	t *testing.T,
) {
	root := t.TempDir()
	writeFiles(t, root, map[string]int{"a/file": 1, "b/file": 2})
	toB, toA := filepath.Join(root, "a", "b"), filepath.Join(root, "b", "a")
	link(t, filepath.Join(root, "b"), toB)
	link(t, filepath.Join(root, "a"), toA)

	got := measure(t, context.Background(), root)

	assert.Equal(t, size{bytes: 3 + linkSize(t, toA) + linkSize(t, toB), files: 4}, got)
}

func TestFootprint_AFolderThatIsItselfALinkIsMeasured(
	t *testing.T,
) {
	elsewhere := t.TempDir()
	writeFiles(t, elsewhere, map[string]int{"game": 700})
	moved := filepath.Join(t.TempDir(), "moved")
	link(t, elsewhere, moved)

	assert.Equal(t, size{bytes: 700, files: 1}, measure(t, context.Background(), moved))
}

func TestFootprint_AFolderThatDoesNotExistIsEmpty(
	t *testing.T,
) {
	assert.Equal(t, size{}, measure(t, context.Background(), filepath.Join(t.TempDir(), "gone")))
}

func TestFootprint_AnUnreadableFolderIsSkipped(
	t *testing.T,
) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("nothing is unreadable to this user")
	}
	root := t.TempDir()
	writeFiles(t, root, map[string]int{"a/file": 1, "locked/file": 50, "z/file": 2})
	locked := filepath.Join(root, "locked")
	require.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	assert.Equal(t, size{bytes: 3, files: 2}, measure(t, context.Background(), root))
}

func TestFootprint_AFolderThatCannotBeReadItselfIsAnError(
	t *testing.T,
) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("nothing is unreadable to this user")
	}
	root := t.TempDir()
	writeFiles(t, root, map[string]int{"file": 50})
	require.NoError(t, os.Chmod(root, 0o000))
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })

	_, _, err := Footprint(context.Background(), root)

	require.ErrorIs(t, err, os.ErrPermission)
}

func TestFootprint_AFolderThatIsALinkToNothingIsAnError(
	t *testing.T,
) {
	moved := filepath.Join(t.TempDir(), "moved")
	link(t, filepath.Join(t.TempDir(), "unplugged"), moved)

	_, _, err := Footprint(context.Background(), moved)

	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestFootprint_WhatDisappearsWhileCounting(
	t *testing.T,
) {
	testCases := []struct {
		name string
		gone string
		want size
	}{
		{name: "a file", gone: "b", want: withoutTheRemovedFile()},
		{name: "a folder", gone: "c", want: size{bytes: 23, files: 3}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			root := t.TempDir()
			writeFiles(t, root, map[string]int{"a": 1, "b": 20, "c/file": 20, "d": 2})
			ctx := &checkedContext{Context: context.Background()}
			ctx.onCheck = removeOnCheck(t, 2, filepath.Join(root, tc.gone))

			assert.Equal(t, tc.want, measure(t, ctx, root))
		})
	}
}

func withoutTheRemovedFile() size {
	isSizeReadWithTheFolder := runtime.GOOS == "windows"
	if isSizeReadWithTheFolder {
		return size{bytes: 43, files: 4}
	}
	return size{bytes: 23, files: 3}
}

func removeOnCheck(
	t *testing.T,
	when int,
	path string,
) func(check int) {
	return func(check int) {
		if check == when {
			require.NoError(t, os.RemoveAll(path))
		}
	}
}

func TestFootprint_StopsWhenNobodyWaits(
	t *testing.T,
) {
	root := t.TempDir()
	writeFiles(t, root, map[string]int{"a": 1, "b": 1, "c": 1, "d": 1})
	cancelled, cancel := context.WithCancel(context.Background())
	ctx := &checkedContext{Context: cancelled, onCheck: func(check int) {
		if check == 3 {
			cancel()
		}
	}}

	bytes, files, err := Footprint(ctx, root)

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, size{}, size{bytes: bytes, files: files})
	assert.Equal(t, 3, ctx.checks)
}
