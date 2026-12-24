package recording_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestLast_KeepsOnlyTheLastLines(
	t *testing.T,
) {
	tests := map[string]struct {
		text  string
		lines int
		want  recording.Kept
	}{
		"fewer than asked":     {"a\nb\n", 3, recording.Kept{Text: []byte("a\nb\n"), Next: 4}},
		"exactly as asked":     {"a\nb\n", 2, recording.Kept{Text: []byte("a\nb\n"), Next: 4}},
		"more than asked":      {"a\nb\nc\n", 2, recording.Kept{Text: []byte("b\nc\n"), Next: 6, Truncated: true}},
		"unfinished last line": {"a\nb\nc", 2, recording.Kept{Text: []byte("b\nc"), Next: 5, Truncated: true}},
		"no newline at all":    {"abc", 1, recording.Kept{Text: []byte("abc"), Next: 3}},
		"blank lines count":    {"a\n\n\n", 2, recording.Kept{Text: []byte("\n\n"), Next: 4, Truncated: true}},
		"no lines":             {"a\n", 0, recording.Kept{Next: 2, Truncated: true}},
		"no lines of nothing":  {"", 0, recording.Kept{}},
		"nothing":              {"", 5, recording.Kept{}},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			rec, file := create(t, t.TempDir(), "one")
			write(t, file, tc.text)

			got := last(t, rec, recording.Part{To: math.MaxInt64, Lines: tc.lines, Bytes: 100})

			assert.Equal(t, string(tc.want.Text), string(got.Text))
			assert.Equal(t, tc.want.Next, got.Next)
			assert.Equal(t, tc.want.Truncated, got.Truncated)
		})
	}
}

func TestLast_LongText_IsReadFromItsEnd(
	t *testing.T,
) {
	line := strings.Repeat("x", 99) + "\n"
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, strings.Repeat(line, 3000))

	got := last(t, rec, recording.Part{To: math.MaxInt64, Lines: 2000, Bytes: 1 << 20})

	assert.Equal(t, strings.Repeat(line, 2000), string(got.Text))
}

func TestLast_MoreThanMayBeGiven_BeginsAtALine(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "one\ntwo\nthree\n")

	got := last(t, rec, recording.Part{To: math.MaxInt64, Lines: 9, Bytes: 12})

	assert.Equal(t, recording.Kept{Text: []byte("two\nthree\n"), Next: 14, Truncated: true}, got)
}

func TestLast_PartThatWasDropped_IsEmpty(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "0123456789abcdef")
	require.NoError(t, rec.Tick())

	got := last(t, rec, recording.Part{From: 1, To: 3, Lines: 9, Bytes: 100})

	assert.Empty(t, got.Text)
}

func TestRead_AcrossHalves_ContinuesWhereItWas(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "0123456789a")
	require.NoError(t, rec.Tick())
	write(t, file, "bcd")

	tests := map[string]struct {
		from   int64
		limit  int64
		want   string
		wantAt int64
	}{
		"both halves":                 {4, 100, "456789abcd", 4},
		"part of the older half":      {4, 2, "45", 4},
		"up to the seam":              {9, 2, "9a", 9},
		"over the seam":               {9, 3, "9ab", 9},
		"current half":                {11, 100, "bcd", 11},
		"inside the current half":     {12, 1, "c", 12},
		"what was dropped is skipped": {0, 100, "123456789abcd", 1},
		"at the end":                  {14, 100, "", 14},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got, at, err := rec.Read(tc.from, tc.limit)

			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
			assert.Equal(t, tc.wantAt, at)
		})
	}
}

func TestReads_FilesAreGone_FindNoFile(
	t *testing.T,
) {
	for _, removed := range []string{"one.old", "one.log"} {
		t.Run(removed, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			rec, file := create(t, folder, "one")
			write(t, file, "0123456789a")
			require.NoError(t, rec.Tick())
			write(t, file, "b")
			require.NoError(t, file.Close())
			require.NoError(t, os.Remove(filepath.Join(folder, removed)))

			_, err := rec.Last(everything)
			require.ErrorIs(t, err, recording.ErrNoFile)

			_, _, err = rec.Read(0, 100)
			assert.ErrorIs(t, err, recording.ErrNoFile)
		})
	}
}

func TestReads_FolderInPlaceOfTheFile_Fail(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, file.Close())
	require.NoError(t, os.Remove(filepath.Join(folder, "one.log")))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "one.log", "inside"), 0o700))

	_, _, err := rec.Read(0, 1)

	assert.ErrorContains(t, err, "recording: ")
	assert.NotErrorIs(t, err, recording.ErrNoFile)
}
