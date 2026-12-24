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

type desk struct {
	printout.Printout
	folder string
	row    *domainRuntime.ArrowRuntime
	fail   error
}

func (d *desk) read(
	context.Context,
	domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return d.row, d.fail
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
	kept := transcript.New(d.folder, 64<<10, make(chan time.Time))
	t.Cleanup(func() { require.NoError(t, kept.Shutdown(context.Background())) })
	return printout.New(kept, d.read)
}

func (d *desk) prints(
	t *testing.T,
	method string,
	executionID string,
	text string,
) {
	t.Helper()
	file := d.Open(t.Context(), ns, method, executionID)
	require.NotNil(t, file)
	_, err := file.WriteString(text)
	require.NoError(t, err)
	require.NoError(t, file.Close())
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

func TestReadOutput_SaysWhatTheLastRunPrinted(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "backup", "run-1", numbered(1, 30))
	tests := map[string]struct {
		row  *domainRuntime.ArrowRuntime
		want bool
	}{
		"it is the arrow's run":  {&domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{ID: "run-1"}}, true},
		"it is the run beside":   {&domainRuntime.ArrowRuntime{SideRun: &domainRuntime.Execution{ID: "run-1"}}, true},
		"another run is going":   {&domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{ID: "run-2"}}, false},
		"nothing is known of it": {nil, false},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			d.row = tc.row

			got, err := d.ReadOutput(t.Context(), ns, "backup", 2)

			require.NoError(t, err)
			assert.Equal(t, models.Output{
				Method: "backup", ExecutionID: "run-1", Text: numbered(29, 30), Truncated: true, Running: tc.want,
			}, got)
		})
	}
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

func TestReadOutput_RowCannotBeRead_Fails(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "backup", "run-1", "done\n")
	d.fail = assert.AnError

	_, err := d.ReadOutput(t.Context(), ns, "backup", 2)

	require.ErrorIs(t, err, assert.AnError)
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

func TestFollowOutput_AnotherRunBeganMeanwhile_IsNotFound(
	t *testing.T,
) {
	kept := &mocks.Transcript{TailFn: func(
		context.Context,
		transcript.Key,
		int,
	) (transcript.Excerpt, error) {
		return transcript.Excerpt{Run: "run-1"}, nil
	}}
	p := printout.New(kept, (&desk{}).read)

	_, err := p.FollowOutput(t.Context(), ns, "backup", 1)

	require.ErrorIs(t, err, apperrors.ErrOutputNotFound)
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
		"half a letter":   {"a" + strings.Repeat("é", 3000), strings.Repeat("é", 2048)},
		"cut in a letter": {strings.Repeat("é", 3000) + "a", strings.Repeat("é", 2047) + "a"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			d := newDesk(t)
			d.prints(t, "_execute", "run-1", tc.text)

			assert.Equal(t, tc.want, d.LastLines(t.Context(), ns, "_execute", "run-1"))
			assert.Empty(t, d.LastLines(t.Context(), ns, "_execute", "run-2"))
			assert.Empty(t, d.LastLines(t.Context(), ns, "backup", "run-1"))
		})
	}
}

func TestOpen_FolderCannotBeMade_DropsTheOutput(
	t *testing.T,
) {
	d := newDesk(t)
	d.folder = filepath.Join(d.folder, "file")
	require.NoError(t, os.WriteFile(d.folder, nil, 0o600))

	assert.Nil(t, d.over(t).Open(t.Context(), ns, "_execute", "run-1"))
}

func TestClose_ArrowWasUninstalled_RemovesAllItPrinted(
	t *testing.T,
) {
	tests := map[string]struct {
		row    *domainRuntime.ArrowRuntime
		method string
		kept   bool
	}{
		"uninstalled":         {&domainRuntime.ArrowRuntime{State: domain.ArrowStateAbsent}, domain.MethodUninstall, false},
		"forgotten":           {nil, domain.MethodUninstall, false},
		"uninstall failed":    {&domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, domain.MethodUninstall, true},
		"install that failed": {&domainRuntime.ArrowRuntime{State: domain.ArrowStateAbsent}, domain.MethodInstall, true},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			d := newDesk(t)
			d.row = tc.row
			d.prints(t, "_execute", "run-1", "hello\n")
			d.prints(t, tc.method, "run-2", "bye\n")

			d.Close(t.Context(), ns, tc.method, "run-2")

			_, err := d.ReadOutput(t.Context(), ns, "_execute", 1)
			assert.Equal(t, tc.kept, err == nil)
		})
	}
}

func TestResume_FindsTheRunAgain(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "_execute", "run-1", "hello\n")
	later := d.over(t)

	assert.Equal(t, "run-1", later.Resume(t.Context(), ns, "_execute", ""))
	assert.Equal(t, "run-1", later.Resume(t.Context(), ns, "_execute", "run-1"))
	assert.Equal(t, "run-9", later.Resume(t.Context(), ns, "_execute", "run-9"))
	assert.Empty(t, later.Resume(t.Context(), other, "_execute", ""))
}

func TestRenameOutput_TakesItAlong(
	t *testing.T,
) {
	d := newDesk(t)
	d.prints(t, "_execute", "run-1", "hello\n")

	require.NoError(t, d.RenameOutput(t.Context(), ns, other))

	got, err := d.ReadOutput(t.Context(), other, "_execute", 1)
	require.NoError(t, err)
	assert.Equal(t, models.Output{Method: "_execute", ExecutionID: "run-1", Text: "hello\n"}, got)
	_, err = d.ReadOutput(t.Context(), ns, "_execute", 1)
	assert.ErrorIs(t, err, apperrors.ErrOutputNotFound)
}

func TestPrintout_DiskFails_NeverStopsTheArrow(
	t *testing.T,
) {
	broken := errors.New("disk is broken")
	kept := &mocks.Transcript{
		CloseFn: func(
			context.Context,
			transcript.Key,
		) error {
			return broken
		},
		WatchFn: func(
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
		TailFn: func(
			context.Context,
			transcript.Key,
			int,
		) (transcript.Excerpt, error) {
			return transcript.Excerpt{}, broken
		},
	}
	p := printout.New(kept, (&desk{}).read)

	p.Close(t.Context(), ns, domain.MethodUninstall, "run-1")
	assert.Equal(t, "run-1", p.Resume(t.Context(), ns, "_execute", "run-1"))
	assert.Empty(t, p.Resume(t.Context(), ns, "_execute", ""))
	assert.Empty(t, p.LastLines(t.Context(), ns, "_execute", "run-1"))
	require.ErrorIs(t, p.RenameOutput(t.Context(), ns, other), broken)
	_, err := p.ReadOutput(t.Context(), ns, "_execute", 1)
	require.ErrorIs(t, err, broken)
	assert.NotErrorIs(t, err, apperrors.ErrOutputNotFound)
}
