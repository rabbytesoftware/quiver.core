package transcript_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
)

const (
	arrow    = domain.Namespace("github.com/user/repo@stable")
	renamed  = domain.Namespace("github.com/user/repo@nightly")
	folder   = "github.com%2Fuser%2Frepo@stable"
	printEnv = "QUIVER_TRANSCRIPT_PRINTER"
)

var key = transcript.Key{Owner: arrow, Method: "_execute", Run: "run-1"}

type bench struct {
	transcript.Transcript
	folder  string
	ticks   chan time.Time
	running sync.Map
}

type printer struct {
	cmd      *exec.Cmd
	requests io.WriteCloser
	answers  *bufio.Reader
}

func TestMain(
	m *testing.M,
) {
	if os.Getenv(printEnv) != "" {
		printOnRequest(os.Stdin, os.Stdout, os.Stderr)
		return
	}
	os.Exit(m.Run())
}

func printOnRequest(
	requests io.Reader,
	out io.Writer,
	done io.Writer,
) {
	lines := bufio.NewScanner(requests)
	for lines.Scan() {
		n, _ := strconv.Atoi(lines.Text())
		_, _ = io.WriteString(out, strings.Repeat("x", n))
		_, _ = fmt.Fprintln(done, "printed")
	}
}

func newBench(
	t *testing.T,
	folder string,
	limit int64,
) *bench {
	t.Helper()
	b := &bench{folder: folder, ticks: make(chan time.Time)}
	b.Transcript = transcript.New(b.folder, limit, b.ticks, b.isRunning)
	t.Cleanup(func() { require.NoError(t, b.Shutdown(context.Background())) })
	return b
}

func (b *bench) isRunning(
	process domainRuntime.ProcessID,
) bool {
	_, isRunning := b.running.Load(process)
	return isRunning
}

func (b *bench) tick() {
	b.ticks <- time.Time{}
	b.ticks <- time.Time{}
}

func (b *bench) follow(
	t *testing.T,
	file *os.File,
	feed transcript.Feed,
	text string,
) string {
	t.Helper()
	write(t, file, text)
	b.tick()
	return <-feed.Parts()
}

func (b *bench) open(
	t *testing.T,
	k transcript.Key,
) *os.File {
	t.Helper()
	sheet, err := b.Open(t.Context(), k)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sheet.File.Close() })
	return sheet.File
}

func write(
	t *testing.T,
	file *os.File,
	text string,
) {
	t.Helper()
	_, err := file.WriteString(text)
	require.NoError(t, err)
}

func receive(
	t *testing.T,
	parts <-chan string,
	length int,
) string {
	t.Helper()
	var got strings.Builder
	for got.Len() < length {
		part, ok := <-parts
		require.True(t, ok, "ended after %q", got.String())
		got.WriteString(part)
	}
	return got.String()
}

func TestTail_WhileAndAfterARun_JoinsTheHalves(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	file := b.open(t, key)
	write(t, file, "one\ntwo\nthree\n")
	b.tick()
	write(t, file, "four\n")
	want := transcript.Excerpt{Run: "run-1", Text: "three\nfour\n", Truncated: true, Running: true}

	got, err := b.Tail(t.Context(), key, 2)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	b.Close(t.Context(), key)
	want.Running = false
	got, err = newBench(t, b.folder, 20).Tail(t.Context(), key, 2)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestTail_AskedUntilTheRunIsOver_EndsWithTheLastWord(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 1000)
	for i := range 300 {
		run := transcript.Key{Owner: arrow, Method: "_execute", Run: strconv.Itoa(i)}
		file := b.open(t, run)
		var writing sync.WaitGroup
		writing.Go(func() {
			_, _ = file.WriteString("the last word\n")
			b.Close(context.Background(), run)
		})

		got, err := b.Tail(t.Context(), run, 1)
		for err == nil && got.Running {
			got, err = b.Tail(t.Context(), run, 1)
		}

		writing.Wait()
		require.NoError(t, err)
		require.Equal(t, "the last word\n", got.Text)
	}
}

func TestTail_ProgramWithoutNewlines_StaysUnderTheLimit(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 1000)
	file := b.open(t, key)
	for range 50 {
		write(t, file, strings.Repeat("x", 400))
		b.tick()
	}

	got, err := b.Tail(t.Context(), key, 1)

	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-1", Text: strings.Repeat("x", 500), Truncated: true, Running: true}, got)
}

func TestNotRecorded_EveryRead_SaysSo(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)

	_, err := b.Tail(t.Context(), key, 1)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)

	_, err = b.Follow(t.Context(), key, 1000)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)

	require.ErrorIs(t, b.Resume(t.Context(), key), transcript.ErrNotRecorded)
	b.Close(t.Context(), key)
}

func TestOpen_FolderCannotBeMade_Fails(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	require.NoError(t, os.WriteFile(filepath.Join(b.folder, folder), nil, 0o600))

	sheet, err := b.Open(t.Context(), key)

	require.ErrorContains(t, err, "transcript: open")
	assert.Zero(t, sheet)
}

func TestFollow_AcrossNewHalves_MissesNothing(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	file := b.open(t, key)
	write(t, file, "before\n")

	feed, err := b.Follow(t.Context(), key, 1000)
	require.NoError(t, err)
	assert.Equal(t, "before\n", receive(t, feed.Parts(), 7))

	var printed, got strings.Builder
	for i := range 30 {
		text := fmt.Sprintf("line %d\n", i)
		printed.WriteString(text)
		write(t, file, text)
		b.tick()
		got.WriteString(receive(t, feed.Parts(), len(text)))
	}
	assert.Equal(t, printed.String(), got.String())

	write(t, file, "last\n")
	b.Close(t.Context(), key)
	assert.Equal(t, "last\n", receive(t, feed.Parts(), 5))
	_, open := <-feed.Parts()
	assert.False(t, open)
}

func TestFollow_RunIsOver_GivesItAndEnds(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	write(t, b.open(t, key), "done\n")

	feed, err := newBench(t, b.folder, 20).Follow(t.Context(), key, 1000)

	require.NoError(t, err)
	assert.Equal(t, "done\n", <-feed.Parts())
	_, open := <-feed.Parts()
	assert.False(t, open)
	assert.NoError(t, feed.Err())
}

func TestFollow_MethodRunsAgain_EndsTheOldOne(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	b.open(t, key)
	feed, err := b.Follow(t.Context(), key, 1000)
	require.NoError(t, err)
	assert.Empty(t, <-feed.Parts())

	b.open(t, transcript.Key{Owner: arrow, Method: "_execute", Run: "run-2"})

	_, open := <-feed.Parts()
	assert.False(t, open)
	got, err := b.Tail(t.Context(), transcript.Key{Owner: arrow, Method: "_execute"}, 5)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-2", Running: true}, got)
	_, err = b.Tail(t.Context(), key, 5)
	assert.ErrorIs(t, err, transcript.ErrNotRecorded)
}

func TestFollow_LetterOfSeveralBytesAcrossTheHalves_GoesOn(
	t *testing.T,
) {
	tests := map[string]struct {
		cut  string
		rest string
	}{
		"a letter":               {"\xe2\x82", "\xac done\n"},
		"it never becomes one":   {"\xe2\x82", "done\n"},
		"bytes that aren't text": {"\xff\xfe\xe2", "\x00\x01\n"},
		"a colour":               {"\x1b[3", "1mred\x1b[0m\n"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			b := newBench(t, t.TempDir(), 2000)
			file := b.open(t, key)
			feed, err := b.Follow(t.Context(), key, 1000)
			require.NoError(t, err)
			require.Empty(t, <-feed.Parts())
			half := strings.Repeat("a", 600)

			got := b.follow(t, file, feed, half)
			got += b.follow(t, file, feed, half+tc.cut)
			got += b.follow(t, file, feed, tc.rest)

			assert.Equal(t, half+half+tc.cut+tc.rest, got)
		})
	}
}

func TestFollow_LagsWhileTheMethodRunsAgain_GetsItsOwnRunToTheEnd(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 1000)
	file := b.open(t, key)
	feed, err := b.Follow(t.Context(), key, 1000)
	require.NoError(t, err)
	later := key
	later.Run = "run-2"

	write(t, file, "the last words\n")
	next := b.open(t, later)
	write(t, next, strings.Repeat("another run\n", 40))
	b.tick()

	assert.Equal(t, "run-1", feed.Run())
	assert.Equal(t, "the last words\n", receive(t, feed.Parts(), 15))
	_, more := <-feed.Parts()
	assert.False(t, more)
	require.NoError(t, feed.Err())
	got, err := b.Tail(t.Context(), later, 1000)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-2", Text: strings.Repeat("another run\n", 40), Running: true}, got)
	assert.NoFileExists(t, filepath.Join(b.folder, folder, "_execute", "run-1.log"))
}

func TestFollow_ArrowIsRemoved_GetsTheLastLinesFirst(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 1000)
	file := b.open(t, key)
	feed, err := b.Follow(t.Context(), key, 1000)
	require.NoError(t, err)
	require.Empty(t, <-feed.Parts())

	write(t, file, "gone\n")
	require.NoError(t, file.Close())
	require.NoError(t, b.Remove(t.Context(), arrow))

	_, err = b.Tail(t.Context(), key, 5)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)
	assert.Equal(t, "gone\n", <-feed.Parts())
	_, more := <-feed.Parts()
	assert.False(t, more)
	require.NoError(t, feed.Err())
	assert.NoDirExists(t, filepath.Join(b.folder, folder))
}

func TestOpen_SeveralArrowsAtOnce_KeepsThemApart(
	t *testing.T,
) {
	const arrows = 20
	b := newBench(t, t.TempDir(), 200)
	var work sync.WaitGroup
	for i := range arrows {
		work.Go(func() {
			k := transcript.Key{Owner: domain.Namespace(fmt.Sprintf("github.com/user/repo%d@stable", i)), Method: "_execute", Run: "run"}
			sheet, err := b.Open(t.Context(), k)
			assert.NoError(t, err)
			_, err = fmt.Fprintf(sheet.File, "arrow %d\n", i)
			assert.NoError(t, errors.Join(err, sheet.File.Close()))
		})
	}
	b.tick()
	work.Wait()

	for i := range arrows {
		k := transcript.Key{Owner: domain.Namespace(fmt.Sprintf("github.com/user/repo%d@stable", i)), Method: "_execute"}
		got, err := b.Tail(t.Context(), k, 5)
		require.NoError(t, err)
		assert.Equal(t, transcript.Excerpt{Run: "run", Text: fmt.Sprintf("arrow %d\n", i), Running: true}, got)
	}
}

func TestOpen_FilesAreForTheirOwnerAlone(
	t *testing.T,
) {
	if runtime.GOOS == "windows" {
		t.Skip("rights come from the folder's owner there")
	}
	b := newBench(t, t.TempDir(), 20)
	write(t, b.open(t, key), "0123456789ab")
	b.tick()

	modes := map[string]os.FileMode{}
	root := filepath.Join(b.folder, folder)
	require.NoError(t, filepath.WalkDir(root, func(
		path string,
		entry os.DirEntry,
		err error,
	) error {
		info, infoErr := entry.Info()
		modes[strings.TrimPrefix(path, root)] = info.Mode().Perm()
		return errors.Join(err, infoErr)
	}))

	assert.Equal(t, map[string]os.FileMode{
		"":                      0o700,
		"/_execute":             0o700,
		"/_execute/latest.json": 0o600,
		"/_execute/run-1.json":  0o600,
		"/_execute/run-1.log":   0o600,
		"/_execute/run-1.old":   0o600,
	}, modes)
}

func TestExcerpt_PartOfARun_IsOnlyThatPart(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 1000)
	sheet, err := b.Open(t.Context(), key)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sheet.File.Close() })
	write(t, sheet.File, "before\n")
	from := sheet.Position()
	write(t, sheet.File, "one\ntwo\n")
	to := sheet.Position()
	write(t, sheet.File, "after\n")

	got, err := b.Excerpt(t.Context(), key, transcript.Part{From: from, To: to, Lines: 9, Bytes: 100})

	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-1", Text: "one\ntwo\n", Truncated: true, Running: true}, got)
}

func TestResume_AfterARestart_KeepsTheLimitAgain(
	t *testing.T,
) {
	before := newBench(t, t.TempDir(), 20)
	file := before.open(t, key)
	write(t, file, "0123456789ab")

	after := newBench(t, before.folder, 20)
	require.NoError(t, after.Resume(t.Context(), key))
	after.tick()

	info, err := file.Stat()
	require.NoError(t, err)
	assert.Zero(t, info.Size())
	got, err := after.Tail(t.Context(), key, 1)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-1", Text: "23456789ab", Truncated: true, Running: true}, got)
}

func TestResume_AnotherRunWasRecorded_LeavesItAlone(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	b.open(t, key)

	other := key
	other.Run = "run-2"

	require.ErrorIs(t, b.Resume(t.Context(), other), transcript.ErrNotRecorded)
}

func TestClose_OfAnEarlierRun_LeavesTheNewOneGoing(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 100)
	b.open(t, key)
	later := key
	later.Run = "run-2"
	file := b.open(t, later)
	feed, err := b.Follow(t.Context(), later, 1000)
	require.NoError(t, err)
	require.Empty(t, <-feed.Parts())

	b.Close(t.Context(), key)
	write(t, file, "still here")
	b.tick()

	assert.Equal(t, "still here", <-feed.Parts())
}

func TestRename_Version_TakesItsOutputAlong(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	stale := transcript.Key{Owner: renamed, Method: "_execute", Run: "stale"}
	for _, k := range []transcript.Key{key, stale} {
		file := b.open(t, k)
		write(t, file, k.Run)
		require.NoError(t, file.Close())
	}

	require.NoError(t, b.Rename(t.Context(), arrow, renamed))
	require.NoError(t, b.Rename(t.Context(), arrow, renamed))

	got, err := b.Tail(t.Context(), transcript.Key{Owner: renamed, Method: "_execute"}, 5)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-1", Text: "run-1", Running: true}, got)
	for _, k := range []transcript.Key{key, stale} {
		_, err = b.Tail(t.Context(), k, 5)
		assert.ErrorIs(t, err, transcript.ErrNotRecorded)
	}
}

func TestRemove_Arrow_LeavesOnlyTheOthers(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	other := transcript.Key{Owner: renamed, Method: "_execute", Run: "other"}
	file := b.open(t, key)
	write(t, file, "0123456789ab")
	b.tick()
	require.NoError(t, file.Close())
	require.NoError(t, b.open(t, other).Close())

	require.NoError(t, b.Remove(t.Context(), arrow))
	require.NoError(t, b.Remove(t.Context(), arrow))

	assert.NoDirExists(t, filepath.Join(b.folder, folder))
	_, err := b.Tail(t.Context(), key, 5)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)
	got, err := b.Tail(t.Context(), other, 5)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "other", Running: true}, got)
}

func (p *printer) print(
	t *testing.T,
	letters int,
) {
	t.Helper()
	_, err := fmt.Fprintln(p.requests, letters)
	require.NoError(t, err)
	_, err = p.answers.ReadString('\n')
	require.NoError(t, err)
}

func (p *printer) end(
	t *testing.T,
) {
	t.Helper()
	require.NoError(t, p.requests.Close())
	require.NoError(t, p.cmd.Wait())
}

func startPrinter(
	t *testing.T,
	file *os.File,
) *printer {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = append(os.Environ(), printEnv+"=1")
	cmd.Stdout = file
	requests, err := cmd.StdinPipe()
	require.NoError(t, err)
	stderr, err := cmd.StderrPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	require.NoError(t, file.Close())
	return &printer{cmd: cmd, requests: requests, answers: bufio.NewReader(stderr)}
}

func TestLimit_AProgramOfTheRunBeforeGoesOnPrinting_IsKeptUntilItEnds(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 2000)
	place := filepath.Join(b.folder, folder, "_execute")
	program := startPrinter(t, b.open(t, key))
	left := domainRuntime.ProcessID{PID: program.cmd.Process.Pid, Birth: "born"}
	b.running.Store(left, true)
	require.NoError(t, b.NoteWriters(t.Context(), key, []domainRuntime.ProcessID{left}))
	require.NoError(t, b.open(t, transcript.Key{Owner: arrow, Method: "_execute", Run: "run-2"}).Close())

	for range 3 {
		program.print(t, 5000)
		b.tick()
		assert.LessOrEqual(t, sizeOf(t, place), int64(2000))
	}

	program.end(t)
	b.running.Delete(left)
	b.tick()
	assert.NoFileExists(t, filepath.Join(place, "run-1.log"))
	assert.FileExists(t, filepath.Join(place, "run-2.log"))
	gone := transcript.Key{Owner: arrow, Method: "_execute", Run: "run-1"}
	assert.ErrorIs(t, b.NoteWriters(t.Context(), gone, nil), transcript.ErrNotRecorded)
}

func sizeOf(
	t *testing.T,
	place string,
) (size int64) {
	t.Helper()
	for _, name := range []string{"run-1.log", "run-1.old"} {
		info, err := os.Stat(filepath.Join(place, name))
		require.NoError(t, err)
		size += info.Size()
	}
	return size
}

func TestLimit_AnotherProgramWrites_FileIsSmallAfterwards(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 2000)
	program := startPrinter(t, b.open(t, key))

	for _, n := range []int{5000, 300} {
		program.print(t, n)
		b.tick()
	}
	program.end(t)

	raw, err := os.ReadFile(filepath.Join(b.folder, folder, "_execute", "run-1.log"))
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("x", 300), string(raw))
}

func TestReads_FileWasDeletedByHand_FindNothing(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	require.NoError(t, b.open(t, key).Close())
	require.NoError(t, os.Remove(filepath.Join(b.folder, folder, "_execute", "run-1.log")))

	_, err := b.Tail(t.Context(), key, 1)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)

	_, err = b.Follow(t.Context(), key, 1000)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)
}

func TestLimit_OlderHalfCannotBeKept_StillHolds(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	file := b.open(t, key)
	require.NoError(t, os.MkdirAll(filepath.Join(b.folder, folder, "_execute", "run-1.tmp", "inside"), 0o700))
	write(t, file, "0123456789ab")

	b.tick()

	got, err := b.Tail(t.Context(), key, 1)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-1", Truncated: true, Running: true}, got)
}

func TestShutdown_CutsOffWhoFollows(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 100)
	b.open(t, key)
	waiting, err := b.Follow(t.Context(), key, 1000)
	require.NoError(t, err)
	require.Empty(t, <-waiting.Parts())
	unread, err := b.Follow(t.Context(), key, 1000)
	require.NoError(t, err)

	require.NoError(t, b.Shutdown(t.Context()))

	late, err := b.Follow(t.Context(), key, 1000)
	require.NoError(t, err)
	want := map[transcript.Feed]error{waiting: context.Canceled, unread: context.Canceled, late: transcript.ErrStopped}
	for feed, err := range want {
		_, more := <-feed.Parts()
		assert.False(t, more)
		assert.ErrorIs(t, feed.Err(), err)
	}
}
