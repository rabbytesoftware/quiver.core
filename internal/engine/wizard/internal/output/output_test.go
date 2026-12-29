package output_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output"
)

const (
	game  = domain.Namespace("github.com/acme/game@stable")
	other = domain.Namespace("github.com/acme/other@stable")
)

func inFolder(
	logs string,
) func() (string, error) {
	return func() (string, error) { return logs, nil }
}

func filesIn(
	t *testing.T,
	logs string,
) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(logs, "output", "*"))
	require.NoError(t, err)
	return files
}

func TestBegin_OneEmptyFileForEachMethod(
	t *testing.T,
) {
	logs := t.TempDir()
	o := output.New(inFolder(logs))

	started := o.Begin(t.Context(), game, domain.MethodExecute)
	require.NoError(t, os.WriteFile(started, []byte("from the last run"), 0o600))
	again := o.Begin(t.Context(), game, domain.MethodExecute)
	stopped := o.Begin(t.Context(), game, domain.MethodStop)
	elsewhere := o.Begin(t.Context(), other, domain.MethodExecute)

	assert.Equal(t, started, again)
	assert.ElementsMatch(t, []string{again, stopped, elsewhere}, filesIn(t, logs))
	printed, err := os.ReadFile(again)
	require.NoError(t, err)
	assert.Empty(t, printed)
}

func TestBegin_OnlyTheUserMayRead(
	t *testing.T,
) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such modes")
	}
	path := output.New(inFolder(t.TempDir())).Begin(t.Context(), game, domain.MethodExecute)

	file, err := os.Stat(path)
	require.NoError(t, err)
	folder, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, []fs.FileMode{0o600, 0o700}, []fs.FileMode{file.Mode().Perm(), folder.Mode().Perm()})
}

func TestOutput_WithoutAFolderNothingFails(
	t *testing.T,
) {
	taken := filepath.Join(t.TempDir(), "taken")
	require.NoError(t, os.WriteFile(taken, nil, 0o600))
	testCases := map[string]func() (string, error){
		"no folder":           func() (string, error) { return "", errors.New("no rights") },
		"a file in its place": inFolder(taken),
	}
	for name, logs := range testCases {
		t.Run(name, func(t *testing.T) {
			ended := make(chan struct{})
			close(ended)
			o := output.New(logs)

			assert.Empty(t, o.Begin(t.Context(), game, domain.MethodExecute))
			o.KeepInLimit(t.Context(), game, domain.MethodExecute, ended)
			o.Drop(t.Context(), game)
		})
	}
}

func TestBegin_WhatStandsInTheWayOfTheFile(
	t *testing.T,
) {
	o := output.New(inFolder(t.TempDir()))
	path := o.Begin(t.Context(), game, domain.MethodExecute)
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.MkdirAll(filepath.Join(path, "full"), 0o700))

	assert.Empty(t, o.Begin(t.Context(), game, domain.MethodExecute))
}

func TestDrop_RemovesWhatOneArrowPrinted(
	t *testing.T,
) {
	logs := t.TempDir()
	o := output.New(inFolder(logs))
	o.Drop(t.Context(), game)
	o.Begin(t.Context(), game, domain.MethodExecute)
	o.Begin(t.Context(), game, domain.MethodInstall)
	kept := o.Begin(t.Context(), other, domain.MethodExecute)

	o.Drop(t.Context(), game)

	assert.Equal(t, []string{kept}, filesIn(t, logs))
}

func TestKeepInLimit_CutsOnlyWhatIsTooLongAndEndsWithTheRun(
	t *testing.T,
) {
	line := append(bytes.Repeat([]byte("x"), 1023), '\n')
	testCases := []struct {
		name  string
		lines int
		left  int
	}{
		{name: "at 8 MB", lines: 8 << 10, left: 8 << 10},
		{name: "above", lines: 8<<10 + 1, left: 1<<10 - 1},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logs := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				o := output.New(inFolder(logs))
				path := o.Begin(t.Context(), game, domain.MethodExecute)
				require.NoError(t, os.WriteFile(path, bytes.Repeat(line, tc.lines), 0o600))
				ended, done := make(chan struct{}), make(chan struct{})
				go func() {
					defer close(done)
					o.KeepInLimit(t.Context(), game, domain.MethodExecute, ended)
				}()

				time.Sleep(1500 * time.Millisecond)
				synctest.Wait()
				close(ended)
				<-done

				left, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, tc.left, bytes.Count(left, []byte("\n")))
			})
		})
	}
}

func TestKeepInLimit_SomethingElseInItsPlaceIsLeftAlone(
	t *testing.T,
) {
	logs := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		o := output.New(inFolder(logs))
		path := o.Begin(t.Context(), game, domain.MethodExecute)
		require.NoError(t, os.Remove(path))
		ended := make(chan struct{})
		go func() {
			time.Sleep(1500 * time.Millisecond)
			close(ended)
		}()

		o.KeepInLimit(t.Context(), game, domain.MethodExecute, ended)

		assert.NoFileExists(t, path)
	})
}
