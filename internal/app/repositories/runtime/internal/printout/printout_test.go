package printout_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/printout"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	ns    = domain.Namespace("github.com/user/repo@stable")
	other = domain.Namespace("github.com/user/repo@nightly")
)

func isAlive(
	process domainRuntime.ProcessID,
) bool {
	return process.PID == 1
}

type desk struct {
	printout.Printout
	folder string
}

func newDesk(
	t *testing.T,
) *desk {
	t.Helper()
	d := &desk{folder: t.TempDir()}
	d.Printout = d.over(t)
	return d
}

func (d *desk) over(
	t *testing.T,
) printout.Printout {
	t.Helper()
	kept := transcript.New(d.folder, 64<<10, make(chan time.Time), isAlive)
	t.Cleanup(func() { require.NoError(t, kept.Shutdown(context.Background())) })
	return printout.New(kept)
}

func (d *desk) prints(
	t *testing.T,
	method string,
	executionID string,
	text string,
) {
	t.Helper()
	sheet := d.Open(t.Context(), ns, method, executionID)
	require.NotNil(t, sheet.File)
	_, err := sheet.File.WriteString(text)
	require.NoError(t, err)
	require.NoError(t, sheet.File.Close())
}

func numbered(
	from int,
	to int,
) string {
	var text strings.Builder
	for i := from; i <= to; i++ {
		text.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	return text.String()
}

func TestReadOutput_SaysWhatTheLastRunPrintedAndWhetherItGoesOn(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "backup", "run-1", numbered(1, 30))
	steps := []struct {
		name    string
		do      func()
		running bool
	}{
		{"it began", func() {}, true},
		{"it is over", func() { d.Close(t.Context(), ns, "backup", "run-1") }, false},
		{"its program was taken back", func() { d.Resume(t.Context(), ns, "backup", "run-1") }, true},
		{"another run ended", func() { d.Close(t.Context(), ns, "backup", "run-2") }, true},
	}

	for _, step := range steps {
		step.do()

		got, err := d.ReadOutput(t.Context(), ns, "backup", 2)

		require.NoError(t, err)
		assert.Equal(t, models.Output{
			Method: "backup", ExecutionID: "run-1", Text: numbered(29, 30), Truncated: true, Running: step.running,
		}, got, step.name)
	}
}

func TestOutput_CouldNotBeKept_SaysWhy(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "backup", "run-1", "saved\n")
	owner, err := os.ReadDir(d.folder)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(d.folder, owner[0].Name(), "backup", "run-2.log"), nil, 0o600))

	assert.Zero(t, d.Open(t.Context(), ns, "backup", "run-2"))

	_, read := d.ReadOutput(t.Context(), ns, "backup", 2)
	_, follow := d.FollowOutput(t.Context(), ns, "backup", 2)
	for _, err := range []error{read, follow} {
		require.ErrorIs(t, err, apperrors.ErrOutputNotFound)
		_, sentence, _ := apperrors.Describe(err)
		assert.Contains(t, sentence, "the output of the last run could not be kept: ")
	}
}

func TestNoteWriters_ARunThatIsStillPrintedInto_KeepsItsFile(
	t *testing.T,
) {
	d := newDesk(t)
	for run, pid := range map[string]int{"run-1": 1, "run-2": 2} {
		d.prints(t, "backup", run, "saved\n")
		d.NoteWriters(t.Context(), ns, "backup", run, []domainRuntime.ProcessID{{PID: pid, Birth: "born"}})
	}
	d.prints(t, "backup", "run-3", "saved\n")

	d.NoteWriters(t.Context(), ns, "backup", "run-4", nil)

	kept, err := filepath.Glob(filepath.Join(d.folder, "*", "backup", "*.log"))
	require.NoError(t, err)
	names := make([]string, 0, len(kept))
	for _, path := range kept {
		names = append(names, filepath.Base(path))
	}
	assert.Equal(t, []string{"run-1.log", "run-3.log"}, names)
}

func TestOutput_NeverRan_IsNotFound(
	t *testing.T,
) {
	d := newDesk(t)

	_, read := d.ReadOutput(t.Context(), ns, "backup", 2)
	_, follow := d.FollowOutput(t.Context(), ns, "backup", 2)

	require.ErrorIs(t, read, apperrors.ErrOutputNotFound)
	require.ErrorIs(t, follow, apperrors.ErrOutputNotFound)
}

func TestFollowOutput_StartsWithTheTailAndEndsWithTheRun(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "backup", "run-1", numbered(1, 30))

	feed, err := d.FollowOutput(t.Context(), ns, "backup", 1)
	require.NoError(t, err)
	first := <-feed.Text
	d.Close(t.Context(), ns, "backup", "run-1")
	_, more := <-feed.Text

	assert.Equal(t, "backup", feed.Method)
	assert.Equal(t, "run-1", feed.ExecutionID)
	assert.Equal(t, "line 30\n", first)
	assert.False(t, more)
	assert.NoError(t, feed.Err())
}

func TestFollowOutput_ReaderLeaves_StopsReading(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "backup", "run-1", "one\n")
	ctx, leave := context.WithCancel(t.Context())
	feed, err := d.FollowOutput(ctx, ns, "backup", 1)
	require.NoError(t, err)
	require.Equal(t, "one\n", <-feed.Text)

	leave()

	_, more := <-feed.Text
	assert.False(t, more)
	assert.ErrorIs(t, feed.Err(), context.Canceled)
}

func TestLastLines_AreTwentyAndFourKilobytesAtMost(
	t *testing.T,
) {
	tests := map[string]struct {
		text string
		want string
	}{
		"few lines":       {"one\ntwo\n", "one\ntwo\n"},
		"many lines":      {numbered(1, 50), numbered(31, 50)},
		"no newline":      {strings.Repeat("x", 9000), strings.Repeat("x", 4096)},
		"last long line":  {"one\n" + strings.Repeat("x", 9000) + "\n", strings.Repeat("x", 4095) + "\n"},
		"half a letter":   {"a" + strings.Repeat("é", 3000), strings.Repeat("é", 2048)},
		"cut in a letter": {strings.Repeat("é", 3000) + "a", strings.Repeat("é", 2047) + "a"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			d := newDesk(t)
			d.prints(t, "_execute", "run-1", tc.text)

			all := transcript.Part{To: int64(len(tc.text))}

			assert.Equal(t, tc.want, d.LastLines(t.Context(), ns, "_execute", "run-1", all))
			assert.Empty(t, d.LastLines(t.Context(), ns, "_execute", "run-2", all))
			assert.Empty(t, d.LastLines(t.Context(), ns, "backup", "run-1", all))
		})
	}
}

func TestLastLines_AreThoseOfTheStepAlone(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "_execute", "run-1", "first step\nsecond step\nthird step\n")
	tests := map[string]struct {
		step transcript.Part
		want string
	}{
		"the first":           {transcript.Part{To: 11}, "first step\n"},
		"one in the middle":   {transcript.Part{From: 11, To: 23}, "second step\n"},
		"one without a word":  {transcript.Part{From: 23, To: 23}, ""},
		"more than was given": {transcript.Part{From: 23, To: 90}, "third step\n"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, d.LastLines(t.Context(), ns, "_execute", "run-1", tc.step))
		})
	}
}

func TestOpen_FolderCannotBeMade_DropsTheOutput(
	t *testing.T,
) {
	d := newDesk(t)
	d.folder = filepath.Join(d.folder, "file")
	require.NoError(t, os.WriteFile(d.folder, nil, 0o600))

	assert.Zero(t, d.over(t).Open(t.Context(), ns, "_execute", "run-1"))
}

func TestRemove_TakesEveryMethodOfTheArrow(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "_execute", "run-1", "hello\n")
	d.prints(t, "_uninstall", "run-2", "bye\n")

	d.Remove(t.Context(), ns)

	for _, method := range []string{"_execute", "_uninstall"} {
		_, err := d.ReadOutput(t.Context(), ns, method, 1)
		assert.ErrorIs(t, err, apperrors.ErrOutputNotFound)
	}
}

func TestFollowOutput_OfAnUninstall_GivesItsLastLinesThenEnds(
	t *testing.T,
) {
	d := newDesk(t)
	sheet := d.Open(t.Context(), ns, domain.MethodUninstall, "run-1")
	feed, err := d.FollowOutput(t.Context(), ns, domain.MethodUninstall, 1)
	require.NoError(t, err)
	require.Empty(t, <-feed.Text)

	_, err = sheet.File.WriteString("all is gone\n")
	require.NoError(t, err)
	require.NoError(t, sheet.File.Close())
	d.Close(t.Context(), ns, domain.MethodUninstall, "run-1")
	d.Remove(t.Context(), ns)

	assert.Equal(t, "all is gone\n", <-feed.Text)
	_, more := <-feed.Text
	assert.False(t, more)
	require.NoError(t, feed.Err())
	_, err = d.ReadOutput(t.Context(), ns, domain.MethodUninstall, 1)
	assert.ErrorIs(t, err, apperrors.ErrOutputNotFound)
}

func TestRenameOutput_TakesItAlong(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "_execute", "run-1", "hello\n")

	require.NoError(t, d.RenameOutput(t.Context(), ns, other))

	got, err := d.ReadOutput(t.Context(), other, "_execute", 1)
	require.NoError(t, err)
	assert.Equal(t, models.Output{Method: "_execute", ExecutionID: "run-1", Text: "hello\n", Running: true}, got)
	_, err = d.ReadOutput(t.Context(), ns, "_execute", 1)
	assert.ErrorIs(t, err, apperrors.ErrOutputNotFound)
}

func TestPrintout_DiskFails_NeverStopsTheArrow(
	t *testing.T,
) {
	broken := errors.New("disk is broken")
	kept := &mocks.Transcript{
		ResumeFn: func(
			context.Context,
			transcript.Key,
		) error {
			return broken
		},
		RemoveFn: func(
			context.Context,
			domain.Namespace,
		) error {
			return broken
		},
		RenameFn: func(
			context.Context,
			domain.Namespace,
			domain.Namespace,
		) error {
			return broken
		},
		ExcerptFn: func(
			context.Context,
			transcript.Key,
			transcript.Part,
		) (transcript.Excerpt, error) {
			return transcript.Excerpt{}, broken
		},
		TailFn: func(
			context.Context,
			transcript.Key,
			int,
		) (transcript.Excerpt, error) {
			return transcript.Excerpt{}, broken
		},
	}
	p := printout.New(kept)

	p.Close(t.Context(), ns, domain.MethodUninstall, "run-1")
	p.Remove(t.Context(), ns)
	p.Resume(t.Context(), ns, "_execute", "run-1")
	assert.Empty(t, p.LastLines(t.Context(), ns, "_execute", "run-1", transcript.Part{To: 9}))
	require.ErrorIs(t, p.RenameOutput(t.Context(), ns, other), broken)
	_, err := p.ReadOutput(t.Context(), ns, "_execute", 1)
	require.ErrorIs(t, err, broken)
	assert.NotErrorIs(t, err, apperrors.ErrOutputNotFound)
}
