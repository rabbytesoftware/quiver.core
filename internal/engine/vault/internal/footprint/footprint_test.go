package footprint

import (
	"context"
	"errors"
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
	bytes, files, err := Count(ctx, path)
	require.NoError(t, err)
	return size{bytes: bytes, files: files}
}

func TestCount_AddsUpEveryFile(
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

func TestCount_ALinkCountsAsItself(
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

func TestCount_LinksInACircleEnd(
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

func TestCount_AFolderThatIsItselfALinkIsMeasured(
	t *testing.T,
) {
	elsewhere := t.TempDir()
	writeFiles(t, elsewhere, map[string]int{"game": 700})
	moved := filepath.Join(t.TempDir(), "moved")
	link(t, elsewhere, moved)

	assert.Equal(t, size{bytes: 700, files: 1}, measure(t, context.Background(), moved))
}

func TestCount_AFolderThatDoesNotExistIsEmpty(
	t *testing.T,
) {
	assert.Equal(t, size{}, measure(t, context.Background(), filepath.Join(t.TempDir(), "gone")))
}

func TestCount_AnUnreadableFolderIsSkipped(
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

func TestCount_AFolderThatCannotBeReadItselfIsAnError(
	t *testing.T,
) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("nothing is unreadable to this user")
	}
	root := t.TempDir()
	writeFiles(t, root, map[string]int{"file": 50})
	require.NoError(t, os.Chmod(root, 0o000))
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })

	_, _, err := Count(context.Background(), root)

	require.ErrorIs(t, err, os.ErrPermission)
}

func TestCount_AFolderThatIsALinkToNothingIsAnError(
	t *testing.T,
) {
	moved := filepath.Join(t.TempDir(), "moved")
	link(t, filepath.Join(t.TempDir(), "unplugged"), moved)

	_, _, err := Count(context.Background(), moved)

	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestCount_WhatDisappearsWhileCountingIsSkipped(
	t *testing.T,
) {
	testCases := []struct {
		name string
		gone string
	}{
		{name: "a file", gone: "b"},
		{name: "a folder", gone: "c"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			root := t.TempDir()
			writeFiles(t, root, map[string]int{"a": 1, "b": 20, "c/file": 20, "d": 2})
			ctx := &checkedContext{Context: context.Background()}
			ctx.onCheck = removeOnCheck(t, 2, filepath.Join(root, tc.gone))

			assert.Equal(t, size{bytes: 23, files: 3}, measure(t, ctx, root))
		})
	}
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

func TestCount_StopsWhenNobodyWaits(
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

	bytes, files, err := Count(ctx, root)

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, size{}, size{bytes: bytes, files: files})
	assert.Equal(t, 3, ctx.checks)
}

func answering(
	moved []string,
	err error,
) MovedOut {
	return func(
		context.Context,
		string,
	) ([]string, error) {
		return moved, err
	}
}

func TestTotal_AddsWhatMovedOut(
	t *testing.T,
) {
	workDir, app, helper := t.TempDir(), t.TempDir(), t.TempDir()
	writeFiles(t, workDir, map[string]int{"record": 100})
	writeFiles(t, app, map[string]int{"Contents/program": 5000, "icon": 30})
	writeFiles(t, helper, map[string]int{"program": 7})
	gone := filepath.Join(app, "gone")
	testCases := []struct {
		name     string
		movedOut []MovedOut
		want     size
	}{
		{name: "nobody to ask", want: size{bytes: 100, files: 1}},
		{name: "nothing moved", movedOut: []MovedOut{answering(nil, nil)}, want: size{bytes: 100, files: 1}},
		{name: "an app", movedOut: []MovedOut{answering([]string{app}, nil)}, want: size{bytes: 5130, files: 3}},
		{name: "two apps", movedOut: []MovedOut{answering([]string{app, helper}, nil)}, want: size{bytes: 5137, files: 4}},
		{name: "an app that went just now", movedOut: []MovedOut{answering([]string{gone, helper}, nil)}, want: size{bytes: 107, files: 2}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			bytes, files, err := Total(context.Background(), workDir, tc.movedOut)

			require.NoError(t, err)
			assert.Equal(t, tc.want, size{bytes: bytes, files: files})
		})
	}
}

func TestTotal_WhenItIsNotKnownWhatMovedOutThereIsNoNumber(
	t *testing.T,
) {
	unknown := errors.New("unknown")

	bytes, files, err := Total(context.Background(), t.TempDir(), []MovedOut{answering(nil, unknown)})

	require.ErrorIs(t, err, unknown)
	assert.Zero(t, bytes)
	assert.Zero(t, files)
}

func TestTotal_EndsWhenTheClientLeavesBeforeTheAppIsCounted(
	t *testing.T,
) {
	left, leave := context.WithCancel(context.Background())
	app := t.TempDir()
	leaving := func(
		context.Context,
		string,
	) ([]string, error) {
		leave()
		return []string{app}, nil
	}

	_, _, err := Total(left, t.TempDir(), []MovedOut{leaving})

	require.ErrorIs(t, err, context.Canceled)
}
