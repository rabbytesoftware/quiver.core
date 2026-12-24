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

func assertOver(
	t *testing.T,
	feed transcript.Feed,
) {
	t.Helper()
	_, more := <-feed.Parts()
	assert.False(t, more)
	assert.NoError(t, feed.Err())
}

func assertNotRecorded(
	t *testing.T,
	b *bench,
) {
	t.Helper()
	_, err := b.Tail(t.Context(), key, 1)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)
	_, err = b.Follow(t.Context(), key, 1000)
	require.ErrorIs(t, err, transcript.ErrNotRecorded)
}

func assertTail(
	t *testing.T,
	b *bench,
	key transcript.Key,
	lines int,
	want transcript.Excerpt,
) {
	t.Helper()
	got, err := b.Tail(t.Context(), key, lines)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}
