package reading_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/reading"
)

type source struct {
	changed  chan struct{}
	text     string
	oldest   int64
	finished bool
	end      int64
	err      error
	errLater error
}

func (s *source) Read(
	from int64,
	limit int64,
) ([]byte, int64, error) {
	if s.err != nil {
		return nil, from, s.err
	}
	select {
	case <-s.changed:
		return nil, from, s.errLater
	default:
	}
	size := int64(len(s.text))
	from = min(max(from, s.oldest), size)
	return []byte(s.text[from:min(from+limit, size)]), from, nil
}

func (s *source) Changed() <-chan struct{} {
	return s.changed
}

func (s *source) End() (int64, bool) {
	return s.end, s.finished
}

func collect(
	parts <-chan string,
) []string {
	var got []string
	for part := range parts {
		got = append(got, part)
	}
	return got
}

func take(
	parts <-chan string,
	count int,
) {
	for range count {
		<-parts
	}
}

func follow(
	ctx context.Context,
	src reading.Source,
	kept []byte,
	next int64,
) <-chan string {
	parts, _ := followed(ctx, src, kept, next)
	return parts
}

func followed(
	ctx context.Context,
	src reading.Source,
	kept []byte,
	next int64,
) (<-chan string, <-chan error) {
	parts := make(chan string)
	ended := make(chan error, 1)
	go func() {
		defer close(parts)
		ended <- reading.Follow(ctx, src, kept, next, parts)
	}()
	return parts, ended
}

func TestFollow_FinishedSource_GivesWhatIsKeptThenTheRest(
	t *testing.T,
) {
	testCases := []struct {
		name string
		src  *source
		kept string
		want []string
	}{
		{"nothing was printed", &source{finished: true}, "", []string{""}},
		{"nothing after what is kept", &source{text: "ab", finished: true, end: 2}, "ab", []string{"ab"}},
		{"more after what is kept", &source{text: "abcd", finished: true, end: 4}, "ab", []string{"ab", "cd"}},
		{"a child that outlives the run is left out", &source{text: "abcdef", finished: true, end: 4}, "ab", []string{"ab", "cd"}},
		{"a letter cut in two is given whole", &source{text: "aéb", finished: true, end: 4}, "a\xc3", []string{"a", "éb"}},
		{"a letter that never ends is given as it is", &source{text: "a\xe2\x82", finished: true, end: 3}, "a", []string{"a", "\xe2\x82"}},
		{"text that is not letters", &source{text: "\x80\x80\x80\x80", finished: true, end: 4}, "", []string{"", "\x80\x80\x80\x80"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			parts, ended := followed(t.Context(), tc.src, []byte(tc.kept), int64(len(tc.kept)))

			assert.Equal(t, tc.want, collect(parts))
			assert.NoError(t, <-ended)
		})
	}
}

func TestFollow_LongText_ComesInParts(
	t *testing.T,
) {
	text := strings.Repeat("0123456789", 10_000)
	src := &source{text: text, finished: true, end: int64(len(text))}

	got := collect(follow(t.Context(), src, nil, 0))

	assert.Len(t, got, 3)
	assert.Equal(t, text, strings.Join(got, ""))
}

func TestFollow_ReaderGoesAway_Ends(
	t *testing.T,
) {
	testCases := []struct {
		name string
		take int
	}{
		{"before it takes anything", 0},
		{"while it waits for more", 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			ctx, cancel := context.WithCancel(t.Context())
			parts, ended := followed(ctx, &source{changed: make(chan struct{})}, nil, 0)
			take(parts, tc.take)

			cancel()

			collect(parts)
			assert.ErrorIs(t, <-ended, context.Canceled)
		})
	}
}

func TestFollow_ReadingFails_SaysSo(
	t *testing.T,
) {
	gone := errors.New("gone")
	src := &source{err: gone, finished: true, end: 9}

	parts, ended := followed(t.Context(), src, []byte("a"), 1)

	assert.Equal(t, []string{"a"}, collect(parts))
	assert.Equal(t, gone, <-ended)
}

func TestFollow_TextWasRemovedBeforeItWasRead_EndsAndSaysSo(
	t *testing.T,
) {
	tests := map[string]*source{
		"while the program prints": {text: "abcdef", oldest: 4},
		"when the run is over":     {text: "abcdef", oldest: 4, finished: true, end: 6},
		"all of the run":           {text: "abcdef", oldest: 4, finished: true, end: 2},
	}
	for name, src := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			parts, ended := followed(t.Context(), src, []byte("a"), 1)

			assert.Equal(t, []string{"a"}, collect(parts))
			assert.ErrorIs(t, <-ended, reading.ErrPassed)
		})
	}
}

func TestFollow_TheOutputWasEmptiedWithinALetter_GoesOnFromTheNewBeginning(
	t *testing.T,
) {
	tests := map[string]struct {
		src  *source
		want []string
	}{
		"something new is printed": {&source{text: "a\xc3......new", oldest: 8, finished: true, end: 11}, []string{"a", "\xc3new"}},
		"nothing more is printed":  {&source{text: "a\xc3......", oldest: 8, finished: true, end: 2}, []string{"a", "\xc3"}},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			parts, ended := followed(t.Context(), tc.src, []byte("a\xc3"), 8)

			assert.Equal(t, tc.want, collect(parts))
			assert.NoError(t, <-ended)
		})
	}
}

type crumbs struct {
	source
}

func (c *crumbs) Read(
	from int64,
	_ int64,
) ([]byte, int64, error) {
	return c.source.Read(from, 1)
}

func TestFollow_ARunIsOverAndItsLetterComesInPieces_IsGivenWhole(
	t *testing.T,
) {
	src := &crumbs{source: source{text: "a\xe2\x82\xacb", finished: true, end: 5}}

	parts, ended := followed(t.Context(), src, []byte("a"), 1)

	assert.Equal(t, []string{"a", "\xe2\x82\xac", "b"}, collect(parts))
	assert.NoError(t, <-ended)
}

func TestFollow_ReadingFailsLater_Ends(
	t *testing.T,
) {
	src := &source{changed: make(chan struct{}), text: "ab", errLater: errors.New("gone")}
	parts := follow(t.Context(), src, []byte("ab"), 2)
	assert.Equal(t, "ab", <-parts)

	close(src.changed)

	assert.Empty(t, collect(parts))
}
