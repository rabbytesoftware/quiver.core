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
