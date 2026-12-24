package transcript_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
)

func TestExcerpt_Last_KeepsOnlyTheLastLines(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		in    transcript.Excerpt
		lines int
		want  transcript.Excerpt
	}{
		{"fewer than asked", transcript.Excerpt{Run: "r", Text: "a\nb\n"}, 3, transcript.Excerpt{Run: "r", Text: "a\nb\n"}},
		{"exactly as asked", transcript.Excerpt{Run: "r", Text: "a\nb\n"}, 2, transcript.Excerpt{Run: "r", Text: "a\nb\n"}},
		{"more than asked", transcript.Excerpt{Run: "r", Text: "a\nb\nc\n"}, 2, transcript.Excerpt{Run: "r", Text: "b\nc\n", Truncated: true}},
		{"unfinished last line", transcript.Excerpt{Text: "a\nb\nc"}, 2, transcript.Excerpt{Text: "b\nc", Truncated: true}},
		{"no newline at all", transcript.Excerpt{Text: "abc"}, 1, transcript.Excerpt{Text: "abc"}},
		{"blank lines count", transcript.Excerpt{Text: "a\n\n\n"}, 2, transcript.Excerpt{Text: "\n\n", Truncated: true}},
		{"already truncated stays so", transcript.Excerpt{Text: "a\n", Truncated: true}, 9, transcript.Excerpt{Text: "a\n", Truncated: true}},
		{"no lines", transcript.Excerpt{Run: "r", Text: "a\n"}, 0, transcript.Excerpt{Run: "r", Truncated: true}},
		{"no lines of nothing", transcript.Excerpt{Run: "r"}, 0, transcript.Excerpt{Run: "r"}},
		{"nothing", transcript.Excerpt{}, 5, transcript.Excerpt{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, tc.in.Last(tc.lines))
		})
	}
}
