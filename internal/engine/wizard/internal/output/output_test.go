package output_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

func runOf(
	ns domain.Namespace,
	method string,
	secrets ...string,
) models.RunRequest {
	return models.RunRequest{Namespace: ns, Method: method, Secrets: secrets}
}

func execute() models.RunRequest {
	return runOf(game, domain.MethodExecute)
}

func executeAs(
	id string,
) models.RunRequest {
	run := execute()
	run.ID = id
	return run
}

func since(
	offset int64,
) models.OutputQuery {
	return models.OutputQuery{Namespace: game, Method: domain.MethodExecute, Since: offset}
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

func read(
	t *testing.T,
	o output.Output,
	query models.OutputQuery,
) domainRuntime.Output {
	t.Helper()
	printed, err := o.Read(t.Context(), query)
	require.NoError(t, err)
	return printed
}

func inFolder(
	logs string,
) func() (string, error) {
	return func() (string, error) { return logs, nil }
}

func filesIn(
	t *testing.T,
	logs string,
	ending string,
) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(logs, "output", "*"+ending))
	require.NoError(t, err)
	return files
}

func TestBegin_EachRunHasAFileOfItsOwnAndTheOldOneGoes(
	t *testing.T,
) {
	logs := t.TempDir()
	o := output.New(inFolder(logs))

	first := o.Begin(t.Context(), execute(), over())
	second := o.Begin(t.Context(), execute(), over())
	stopped := o.Begin(t.Context(), runOf(game, domain.MethodStop), over())
	elsewhere := o.Begin(t.Context(), runOf(other, domain.MethodExecute), over())

	assert.NotEqual(t, first, second)
	assert.ElementsMatch(t, []string{second, stopped, elsewhere}, filesIn(t, logs, ".log"))
	assert.Len(t, filesIn(t, logs, ".json"), 3)
}

func TestBegin_OnlyTheUserMayRead(
	t *testing.T,
) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such modes")
	}
	path := output.New(inFolder(t.TempDir())).Begin(t.Context(), execute(), over())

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

			assert.Empty(t, o.Begin(t.Context(), execute(), over()))
			o.TakeUp(t.Context(), execute(), over())
			_, err := o.Read(t.Context(), since(0))
			require.Error(t, err)
			o.Move(t.Context(), game, other)
			o.Drop(t.Context(), game)
		})
	}
}

func TestBegin_WhatStandsInTheWay(
	t *testing.T,
) {
	for _, ending := range []string{".0.log", ".json.new"} {
		t.Run(ending, func(t *testing.T) {
			logs := t.TempDir()
			o := output.New(inFolder(logs))
			path := o.Begin(t.Context(), execute(), over())
			o.Drop(t.Context(), game)
			blocked := strings.TrimSuffix(path, ".0.log") + ending
			require.NoError(t, os.MkdirAll(filepath.Join(blocked, "full"), 0o700))

			assert.Empty(t, o.Begin(t.Context(), execute(), over()))
			_, err := o.Read(t.Context(), since(0))
			require.ErrorIs(t, err, models.ErrNoOutput)
		})
	}
}

func TestBegin_WhatCouldNotBeRemovedBeforeGoesLater(
	t *testing.T,
) {
	logs := t.TempDir()
	o := output.New(inFolder(logs))
	left := o.Begin(t.Context(), execute(), over())
	o.Drop(t.Context(), game)
	require.NoError(t, os.WriteFile(left, []byte("still held then"), 0o600))

	kept := o.Begin(t.Context(), runOf(other, domain.MethodExecute), over())

	assert.Equal(t, []string{kept}, filesIn(t, logs, ".log"))
}

func TestBegin_ARunWithoutAFileDoesNotTurnTheOffsetsBack(
	t *testing.T,
) {
	o := output.New(inFolder(t.TempDir()))
	path := o.Begin(t.Context(), execute(), over())
	say(t, path, "old\n")
	blocked := strings.TrimSuffix(path, ".0.log") + ".json.new"
	require.NoError(t, os.MkdirAll(blocked, 0o700))
	require.Empty(t, o.Begin(t.Context(), execute(), over()))
	require.NoError(t, os.Remove(blocked))

	say(t, o.Begin(t.Context(), execute(), over()), "a longer text\n")

	assert.Equal(t, domainRuntime.Output{Text: "a longer text\n", Next: 19, Reset: true}, read(t, o, since(4)))
}

func TestMove_TheOutputIsFoundUnderTheOtherNameOnly(
	t *testing.T,
) {
	logs := t.TempDir()
	o := output.New(inFolder(logs))
	say(t, o.Begin(t.Context(), runOf(other, domain.MethodExecute), over()), "older\n")
	say(t, o.Begin(t.Context(), runOf(game, domain.MethodExecute, "hunter22"), over()), "it is hunter22\n")
	say(t, o.Begin(t.Context(), runOf(game, domain.MethodInstall), over()), "installed\n")

	o.Move(t.Context(), game, other)
	o.Move(t.Context(), game, other)

	_, err := o.Read(t.Context(), since(0))
	require.ErrorIs(t, err, models.ErrNoOutput)
	executed := read(t, o, models.OutputQuery{Namespace: other, Method: domain.MethodExecute, Since: 6})
	assert.Equal(t, domainRuntime.Output{Text: "it is [redacted]\n", Next: 22, Reset: true}, executed)
	installed := read(t, o, models.OutputQuery{Namespace: other, Method: domain.MethodInstall})
	assert.Equal(t, domainRuntime.Output{Text: "installed\n", Next: 10}, installed)
	assert.Len(t, filesIn(t, logs, ""), 4)
}

func TestMove_ThereAndBackNoOffsetComesTwice(
	t *testing.T,
) {
	o := output.New(inFolder(t.TempDir()))
	say(t, o.Begin(t.Context(), executeAs("first"), over()), "a first run\n")
	seen := read(t, o, since(0)).Next
	say(t, o.Begin(t.Context(), executeAs("second"), over()), "the second run is longer\n")

	o.Move(t.Context(), game, other)
	o.Move(t.Context(), other, game)

	assert.Equal(t, domainRuntime.Output{ExecutionID: "second", Text: "the second run is longer\n", Next: 38, Reset: true}, read(t, o, since(seen)))
}

func TestMove_GoesOnWhereItWasCutOff(
	t *testing.T,
) {
	const text = "printed\n"
	testCases := []struct {
		name  string
		cutIn func(t *testing.T, note, newNote string)
	}{
		{name: "before the new note", cutIn: func(*testing.T, string, string) {}},
		{name: "before the file", cutIn: func(t *testing.T, note, newNote string) {
			require.NoError(t, os.WriteFile(newNote, []byte(`{"file":"gone","start":0}`), 0o600))
		}},
		{name: "before the old note", cutIn: func(t *testing.T, note, newNote string) {
			raw, err := os.ReadFile(note)
			require.NoError(t, err)
			file, newFile := strings.TrimSuffix(note, ".json")+".0.log", strings.TrimSuffix(newNote, ".json")+".0.log"
			require.NoError(t, os.Rename(file, newFile))
			require.NoError(t, os.WriteFile(newNote, bytes.ReplaceAll(raw, []byte(filepath.Base(file)), []byte(filepath.Base(newFile))), 0o600))
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logs := t.TempDir()
			o := output.New(inFolder(logs))
			newNote := strings.TrimSuffix(o.Begin(t.Context(), runOf(other, domain.MethodExecute), over()), ".0.log") + ".json"
			o.Drop(t.Context(), other)
			path := o.Begin(t.Context(), execute(), over())
			say(t, path, text)
			tc.cutIn(t, strings.TrimSuffix(path, ".0.log")+".json", newNote)

			o.Move(t.Context(), game, other)

			assert.Equal(t, text, read(t, o, models.OutputQuery{Namespace: other, Method: domain.MethodExecute}).Text)
			_, err := o.Read(t.Context(), since(0))
			require.ErrorIs(t, err, models.ErrNoOutput)
			assert.Len(t, filesIn(t, logs, ""), 2)
		})
	}
}

func TestMove_WhatCannotBeNotedStaysWhereItIs(
	t *testing.T,
) {
	o := output.New(inFolder(t.TempDir()))
	blocked := strings.TrimSuffix(o.Begin(t.Context(), runOf(other, domain.MethodExecute), over()), ".0.log") + ".json.new"
	o.Drop(t.Context(), other)
	require.NoError(t, os.MkdirAll(blocked, 0o700))
	say(t, o.Begin(t.Context(), execute(), over()), "printed\n")

	o.Move(t.Context(), game, other)

	assert.Equal(t, "printed\n", read(t, o, since(0)).Text)
}

func TestMove_WhatCannotBeMovedStaysOut(
	t *testing.T,
) {
	for name, spoil := range map[string]func(path string) error{
		"a note that can't be read": func(path string) error {
			return os.WriteFile(strings.TrimSuffix(path, ".0.log")+".json", []byte("{"), 0o600)
		},
		"a file that is gone": os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			o := output.New(inFolder(t.TempDir()))
			require.NoError(t, spoil(o.Begin(t.Context(), execute(), over())))

			o.Move(t.Context(), game, other)

			_, err := o.Read(t.Context(), models.OutputQuery{Namespace: other, Method: domain.MethodExecute})
			require.ErrorIs(t, err, models.ErrNoOutput)
		})
	}
}

func TestDrop_RemovesWhatOneArrowPrinted(
	t *testing.T,
) {
	logs := t.TempDir()
	o := output.New(inFolder(logs))
	o.Drop(t.Context(), game)
	o.Begin(t.Context(), execute(), over())
	o.Begin(t.Context(), runOf(game, domain.MethodInstall), over())
	kept := o.Begin(t.Context(), runOf(other, domain.MethodExecute), over())

	o.Drop(t.Context(), game)

	assert.Equal(t, []string{kept}, filesIn(t, logs, ".log"))
	assert.Len(t, filesIn(t, logs, ""), 2)
}

func TestLimit_CutsOnlyWhatIsTooLongAndOffsetsStayTrue(
	t *testing.T,
) {
	line := append(bytes.Repeat([]byte("x"), 1023), '\n')
	testCases := []struct {
		name  string
		lines int
		left  int
		early bool
	}{
		{name: "at 8 MB", lines: 8 << 10, left: 8 << 10},
		{name: "above", lines: 8<<10 + 1, left: 1<<10 - 1, early: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logs := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				o, ended := output.New(inFolder(logs)), make(chan struct{})
				path := o.Begin(t.Context(), executeAs("long"), ended)
				say(t, path, string(bytes.Repeat(line, tc.lines)))

				time.Sleep(1500 * time.Millisecond)
				synctest.Wait()

				left, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, tc.left, bytes.Count(left, []byte("\n")))
				say(t, path, "last\n")
				end := int64(tc.lines) << 10
				assert.Equal(t, domainRuntime.Output{ExecutionID: "long", Text: "last\n", Next: end + 5, Running: true}, read(t, o, since(end)))
				first := read(t, o, since(1<<10))
				assert.Equal(t, tc.early, first.Reset)
				assert.Equal(t, string(bytes.Repeat(line, 256)), first.Text)
				close(ended)
				synctest.Wait()
			})
		})
	}
}

func TestLimit_NothingIsCutThatCouldNotBeNoted(
	t *testing.T,
) {
	logs := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		o, ended := output.New(inFolder(logs)), make(chan struct{})
		path := o.Begin(t.Context(), execute(), ended)
		say(t, path, strings.Repeat("a line\n", 2<<20))
		require.NoError(t, os.MkdirAll(strings.TrimSuffix(path, ".0.log")+".json.new", 0o700))

		time.Sleep(1500 * time.Millisecond)
		synctest.Wait()
		close(ended)

		assert.Equal(t, domainRuntime.Output{Text: "a line\n", Next: 14 << 20}, read(t, o, since(14<<20-7)))
	})
}

func TestLimit_AFileThatIsGoneIsLeftAlone(
	t *testing.T,
) {
	logs := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		o, ended := output.New(inFolder(logs)), make(chan struct{})
		path := o.Begin(t.Context(), execute(), ended)
		o.Drop(t.Context(), game)

		time.Sleep(1500 * time.Millisecond)
		synctest.Wait()
		close(ended)

		assert.NoFileExists(t, path)
	})
}

func TestRead_WhatWasPrintedSinceThenWithoutTheSecretsOfItsRun(
	t *testing.T,
) {
	ended := make(chan struct{})
	o := output.New(inFolder(t.TempDir()))
	path := o.Begin(t.Context(), runOf(game, domain.MethodExecute, "hunter22"), ended)
	say(t, path, "one\nmy hunter22 key\nhalf")
	o.Begin(t.Context(), runOf(game, domain.MethodStop), over())

	during := read(t, o, since(4))
	close(ended)
	after := read(t, o, since(during.Next))

	assert.Equal(t, domainRuntime.Output{Text: "my [redacted] key\n", Next: 20, Running: true}, during)
	assert.Equal(t, domainRuntime.Output{Text: "half", Next: 24}, after)
}

func TestRead_AnotherRunIsToldApartWhateverItPrinted(
	t *testing.T,
) {
	o := output.New(inFolder(t.TempDir()))
	say(t, o.Begin(t.Context(), execute(), over()), "old\n")
	before := read(t, o, since(models.NewestOutput))
	say(t, o.Begin(t.Context(), execute(), over()), "a much longer text\n")

	after := read(t, o, since(before.Next))

	assert.Equal(t, domainRuntime.Output{Text: "a much longer text\n", Next: 24, Reset: true}, after)
	assert.Equal(t, domainRuntime.Output{Next: 24}, read(t, o, since(after.Next)))
}

func TestRead_AfterARestart(
	t *testing.T,
) {
	logs := t.TempDir()
	path := output.New(inFolder(logs)).Begin(t.Context(), runOf(game, domain.MethodExecute, "hunter22"), over())
	say(t, path, "it is hunter22\n")
	restarted := output.New(inFolder(logs))

	unknown := read(t, restarted, since(0))
	restarted.TakeUp(t.Context(), execute(), t.Context().Done())
	taken := read(t, restarted, since(0))

	assert.Equal(t, domainRuntime.Output{Text: "it is [redacted]\n", Next: 15}, unknown)
	assert.Equal(t, domainRuntime.Output{Text: "it is [redacted]\n", Next: 15, Running: true}, taken)
}

func TestRead_WhatNeverPrinted(
	t *testing.T,
) {
	_, err := output.New(inFolder(t.TempDir())).Read(t.Context(), since(0))

	require.ErrorIs(t, err, models.ErrNoOutput)
}

func TestRead_WhatCannotBeRead(
	t *testing.T,
) {
	for name, spoil := range map[string]func(path string) error{
		"the note": func(path string) error {
			return os.WriteFile(strings.TrimSuffix(path, ".0.log")+".json", []byte("{"), 0o600)
		},
		"the file": os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			o := output.New(inFolder(t.TempDir()))
			require.NoError(t, spoil(o.Begin(t.Context(), execute(), over())))

			_, err := o.Read(t.Context(), since(0))

			require.Error(t, err)
			assert.NotErrorIs(t, err, models.ErrNoOutput)
		})
	}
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
				w.output.Begin(t.Context(), execute(), w.next)
			},
			want: domainRuntime.Output{Next: 1, Reset: true, Running: true},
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
				path := o.Begin(ctx, execute(), ended)
				query := since(0)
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

func TestRead_SaysWhoseTextItIs(
	t *testing.T,
) {
	logs := t.TempDir()
	o := output.New(inFolder(logs))
	say(t, o.Begin(t.Context(), executeAs("first"), over()), "first\n")
	assert.Equal(t, "first", read(t, o, since(0)).ExecutionID)

	path := o.Begin(t.Context(), executeAs("second"), over())
	restarted := output.New(inFolder(logs))
	restarted.TakeUp(t.Context(), executeAs("second"), over())
	assert.Equal(t, domainRuntime.Output{ExecutionID: "second", Next: 7, Reset: true}, read(t, restarted, since(0)))

	note := strings.TrimSuffix(path, ".7.log") + ".json"
	noted, err := os.ReadFile(note)
	require.NoError(t, err)
	older := strings.Replace(string(noted), `"execution_id":"second",`, "", 1)
	require.NotEqual(t, string(noted), older)
	require.NoError(t, os.WriteFile(note, []byte(older), 0o600))
	assert.Equal(t, domainRuntime.Output{Next: 7, Reset: true}, read(t, restarted, since(0)))
}
