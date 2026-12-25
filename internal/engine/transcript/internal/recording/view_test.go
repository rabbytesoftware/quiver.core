package recording_test

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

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
