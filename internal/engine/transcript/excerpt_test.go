package transcript_test

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
)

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
