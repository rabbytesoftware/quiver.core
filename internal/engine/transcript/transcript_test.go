package transcript_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/reading"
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
	folder string
	ticks  chan time.Time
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
	b.Transcript = transcript.New(b.folder, limit, b.ticks)
	t.Cleanup(func() { require.NoError(t, b.Shutdown(context.Background())) })
	return b
}

func (b *bench) tick() {
	b.ticks <- time.Time{}
	b.ticks <- time.Time{}
}

func (b *bench) open(
	t *testing.T,
	k transcript.Key,
) *os.File {
	t.Helper()
	file, err := b.Open(t.Context(), k)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	return file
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
	want := transcript.Excerpt{Run: "run-1", Text: "three\nfour\n", Truncated: true}

	got, err := b.Tail(t.Context(), key, 2)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	require.NoError(t, b.Close(t.Context(), key))
	got, err = newBench(t, b.folder, 20).Tail(t.Context(), key, 2)
	require.NoError(t, err)
	assert.Equal(t, want, got)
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
	assert.Equal(t, transcript.Excerpt{Run: "run-1", Text: strings.Repeat("x", 500), Truncated: true}, got)
}

func TestNotRecorded_EveryRead_SaysSo(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)

	_, err := b.Tail(t.Context(), key, 1)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)

	_, err = b.Follow(t.Context(), key, 1000)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)

	require.ErrorIs(t, b.Watch(t.Context(), key), transcript.ErrNotRecorded)
	require.NoError(t, b.Close(t.Context(), key))
}

func TestOpen_FolderCannotBeMade_Fails(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	require.NoError(t, os.WriteFile(filepath.Join(b.folder, folder), nil, 0o600))

	file, err := b.Open(t.Context(), key)

	require.ErrorContains(t, err, "transcript: open")
	assert.Nil(t, file)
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
	require.NoError(t, b.Close(t.Context(), key))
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
	got, err := b.Tail(t.Context(), key, 5)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-2"}, got)
}

func TestWatch_AfterARestart_KeepsTheLimitAgain(
	t *testing.T,
) {
	before := newBench(t, t.TempDir(), 20)
	file := before.open(t, key)
	write(t, file, "0123456789ab")

	after := newBench(t, before.folder, 20)
	require.NoError(t, after.Watch(t.Context(), key))
	after.tick()

	info, err := file.Stat()
	require.NoError(t, err)
	assert.Zero(t, info.Size())
	got, err := after.Tail(t.Context(), key, 1)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-1", Text: "23456789ab", Truncated: true}, got)
}

func TestWatch_AnotherRunWasRecorded_LeavesItAlone(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	b.open(t, key)

	other := key
	other.Run = "run-2"

	require.ErrorIs(t, b.Watch(t.Context(), other), transcript.ErrNotRecorded)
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

	require.NoError(t, b.Close(t.Context(), key))
	write(t, file, "still here")
	b.tick()

	assert.Equal(t, "still here", <-feed.Parts())
}

func TestRename_Version_TakesItsOutputAlong(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	stale := transcript.Key{Owner: renamed, Method: "_install", Run: "stale"}
	for _, k := range []transcript.Key{key, stale} {
		file := b.open(t, k)
		write(t, file, k.Run)
		require.NoError(t, file.Close())
	}

	require.NoError(t, b.Rename(t.Context(), arrow, renamed))
	require.NoError(t, b.Rename(t.Context(), arrow, renamed))

	got, err := b.Tail(t.Context(), transcript.Key{Owner: renamed, Method: "_execute"}, 5)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-1", Text: "run-1"}, got)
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
	assert.Equal(t, transcript.Excerpt{Run: "other"}, got)
}

func TestLimit_AnotherProgramWrites_FileIsSmallAfterwards(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 2000)
	file := b.open(t, key)

	program := exec.CommandContext(t.Context(), os.Args[0])
	program.Env = append(os.Environ(), printEnv+"=1")
	program.Stdout = file
	requests, err := program.StdinPipe()
	require.NoError(t, err)
	stderr, err := program.StderrPipe()
	require.NoError(t, err)
	require.NoError(t, program.Start())
	require.NoError(t, file.Close())
	answers := bufio.NewReader(stderr)

	for _, n := range []int{5000, 300} {
		_, err = fmt.Fprintln(requests, n)
		require.NoError(t, err)
		_, err = answers.ReadString('\n')
		require.NoError(t, err)
		b.tick()
	}
	require.NoError(t, requests.Close())
	require.NoError(t, program.Wait())

	raw, err := os.ReadFile(filepath.Join(b.folder, folder, "_execute.log"))
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("x", 300), string(raw))
}

func TestReads_FileWasDeletedByHand_Fail(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	require.NoError(t, b.open(t, key).Close())
	require.NoError(t, os.Remove(filepath.Join(b.folder, folder, "_execute.log")))

	_, err := b.Tail(t.Context(), key, 1)
	require.ErrorContains(t, err, "transcript: tail")

	_, err = b.Follow(t.Context(), key, 1000)
	require.ErrorContains(t, err, "transcript: follow")
}

func TestLimit_OlderHalfCannotBeKept_StillHolds(
	t *testing.T,
) {
	b := newBench(t, t.TempDir(), 20)
	file := b.open(t, key)
	require.NoError(t, os.MkdirAll(filepath.Join(b.folder, folder, "_execute.tmp", "inside"), 0o700))
	write(t, file, "0123456789ab")

	b.tick()

	got, err := b.Tail(t.Context(), key, 1)
	require.NoError(t, err)
	assert.Equal(t, transcript.Excerpt{Run: "run-1", Truncated: true}, got)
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
	for _, feed := range []transcript.Feed{waiting, unread, late} {
		_, more := <-feed.Parts()
		assert.False(t, more)
		assert.ErrorIs(t, feed.Err(), reading.ErrStopped)
	}
}
