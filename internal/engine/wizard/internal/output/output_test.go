package output_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/output"
)

const (
	game  = domain.Namespace("github.com/acme/game@stable")
	other = domain.Namespace("github.com/acme/other@stable")
)

func over() <-chan struct{} {
	ended := make(chan struct{})
	close(ended)
	return ended
}

func wanting(
	since int64,
) models.OutputQuery {
	return models.OutputQuery{Namespace: game, Method: domain.MethodExecute, Since: since}
}

func say(
	t *testing.T,
	path string,
	text string,
) {
	t.Helper()
	program, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	require.NoError(t, err)
	_, err = program.WriteString(text)
	require.NoError(t, err)
	require.NoError(t, program.Close())
}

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

	started := o.Begin(t.Context(), game, domain.MethodExecute, over())
	require.NoError(t, os.WriteFile(started, []byte("from the last run"), 0o600))
	again := o.Begin(t.Context(), game, domain.MethodExecute, over())
	stopped := o.Begin(t.Context(), game, domain.MethodStop, over())
	elsewhere := o.Begin(t.Context(), other, domain.MethodExecute, over())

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
	path := output.New(inFolder(t.TempDir())).Begin(t.Context(), game, domain.MethodExecute, over())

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
			o := output.New(logs)

			assert.Empty(t, o.Begin(t.Context(), game, domain.MethodExecute, over()))
			o.TakeUp(t.Context(), game, domain.MethodExecute, over())
			_, err := o.Read(t.Context(), wanting(0))
			require.Error(t, err)
			o.Drop(t.Context(), game)
		})
	}
}

func TestBegin_WhatStandsInTheWayOfTheFile(
	t *testing.T,
) {
	o := output.New(inFolder(t.TempDir()))
	path := o.Begin(t.Context(), game, domain.MethodExecute, over())
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.MkdirAll(filepath.Join(path, "full"), 0o700))

	assert.Empty(t, o.Begin(t.Context(), game, domain.MethodExecute, over()))
}

func TestDrop_RemovesWhatOneArrowPrinted(
	t *testing.T,
) {
	logs := t.TempDir()
	o := output.New(inFolder(logs))
	o.Drop(t.Context(), game)
	o.Begin(t.Context(), game, domain.MethodExecute, over())
	o.Begin(t.Context(), game, domain.MethodInstall, over())
	kept := o.Begin(t.Context(), other, domain.MethodExecute, over())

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
				path := o.Begin(t.Context(), game, domain.MethodExecute, over())
				require.NoError(t, os.WriteFile(path, bytes.Repeat(line, tc.lines), 0o600))
				ended := make(chan struct{})
				o.TakeUp(t.Context(), game, domain.MethodExecute, ended)

				time.Sleep(1500 * time.Millisecond)
				synctest.Wait()
				close(ended)
				synctest.Wait()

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
		path := o.Begin(t.Context(), game, domain.MethodExecute, over())
		require.NoError(t, os.Remove(path))
		ended := make(chan struct{})
		o.TakeUp(t.Context(), game, domain.MethodExecute, ended)

		time.Sleep(1500 * time.Millisecond)
		synctest.Wait()
		close(ended)

		assert.NoFileExists(t, path)
	})
}

func TestRead_WhatWasPrintedSinceThenWithoutTheSecrets(
	t *testing.T,
) {
	ended := make(chan struct{})
	o := output.New(inFolder(t.TempDir()))
	path := o.Begin(t.Context(), game, domain.MethodExecute, ended)
	say(t, path, "one\nmy hunter22 key\nhalf")
	query := wanting(4)
	query.Secrets = []string{"hunter22"}

	during, err := o.Read(t.Context(), query)
	require.NoError(t, err)
	close(ended)
	query.Since = during.Next
	after, err := o.Read(t.Context(), query)
	require.NoError(t, err)

	assert.Equal(t, domainRuntime.Output{Text: "my [redacted] key\n", Next: 20, Running: true}, during)
	assert.Equal(t, domainRuntime.Output{Text: "half", Next: 24}, after)
}

func TestRead_AfterARestartWhatWasTakenUpIsRunning(
	t *testing.T,
) {
	logs := t.TempDir()
	say(t, output.New(inFolder(logs)).Begin(t.Context(), game, domain.MethodExecute, over()), "before\n")
	restarted := output.New(inFolder(logs))

	unknown, err := restarted.Read(t.Context(), wanting(0))
	require.NoError(t, err)
	restarted.TakeUp(t.Context(), game, domain.MethodExecute, t.Context().Done())
	taken, err := restarted.Read(t.Context(), wanting(0))
	require.NoError(t, err)

	assert.Equal(t, domainRuntime.Output{Text: "before\n", Next: 7}, unknown)
	assert.Equal(t, domainRuntime.Output{Text: "before\n", Next: 7, Running: true}, taken)
}

func TestRead_WhatNeverPrinted(
	t *testing.T,
) {
	_, err := output.New(inFolder(t.TempDir())).Read(t.Context(), wanting(0))

	require.ErrorIs(t, err, models.ErrNoOutput)
}

func TestRead_WhatCannotBeRead(
	t *testing.T,
) {
	o := output.New(inFolder(t.TempDir()))
	path := o.Begin(t.Context(), game, domain.MethodExecute, over())
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.Mkdir(path, 0o700))

	_, err := o.Read(t.Context(), wanting(0))

	require.Error(t, err)
	assert.NotErrorIs(t, err, models.ErrNoOutput)
}

type waiting struct {
	output output.Output
	path   string
	end    func()
	leave  func()
	next   chan struct{}
}

func TestRead_Waiting(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		meantime func(t *testing.T, w waiting)
		want     domainRuntime.Output
		err      error
	}{
		{
			name:     "until something is printed",
			meantime: func(t *testing.T, w waiting) { say(t, w.path, "news\n") },
			want:     domainRuntime.Output{Text: "news\n", Next: 5, Running: true},
		},
		{
			name:     "until the run ends",
			meantime: func(_ *testing.T, w waiting) { w.end() },
		},
		{
			name: "until another run begins",
			meantime: func(t *testing.T, w waiting) {
				w.output.Begin(t.Context(), game, domain.MethodExecute, w.next)
			},
			want: domainRuntime.Output{Reset: true, Running: true},
		},
		{
			name:     "until the reader leaves",
			meantime: func(_ *testing.T, w waiting) { w.leave() },
			err:      context.Canceled,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logs := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				ctx, leave := context.WithCancel(t.Context())
				ended, next := make(chan struct{}), make(chan struct{})
				end := sync.OnceFunc(func() { close(ended) })
				o := output.New(inFolder(logs))
				path := o.Begin(ctx, game, domain.MethodExecute, ended)
				query := wanting(0)
				query.Wait = true
				answers := make(chan domainRuntime.Output, 1)
				var err error
				go func() {
					var got domainRuntime.Output
					got, err = o.Read(ctx, query)
					answers <- got
				}()
				synctest.Wait()

				tc.meantime(t, waiting{output: o, path: path, end: end, leave: leave, next: next})

				got := <-answers
				require.ErrorIs(t, err, tc.err)
				assert.Equal(t, tc.want, got)
				end()
				close(next)
				leave()
			})
		})
	}
}
