package recording

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopiedIn_KnowsItsRunAndWhereItBegan(
	t *testing.T,
) {
	tests := map[string]struct {
		file    string
		want    copied
		isThere bool
	}{
		"a copy":                {"one.old-12", copied{suffix: ".old-12", from: 12, to: 16}, true},
		"the older half itself": {"one.old", copied{}, false},
		"no number":             {"one.old-x", copied{}, false},
		"another run's":         {"two.old-12", copied{}, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			root := rootWith(t, "text")
			require.NoError(t, root.WriteFile(tc.file, []byte("kept"), 0o600))

			found, isThere, err := copiedIn(root, "one")

			require.NoError(t, err)
			assert.Equal(t, tc.isThere, isThere)
			assert.Equal(t, tc.want, found)
		})
	}
}

func TestIsSame_LongerThanABlock(
	t *testing.T,
) {
	long, refused := strings.Repeat("beat\n", block), errors.New("refused")
	tests := map[string]struct {
		one   io.Reader
		other io.Reader
		want  bool
		err   error
	}{
		"the same":                {strings.NewReader(long), strings.NewReader(long), true, nil},
		"as long as a block":      {strings.NewReader(long[:block]), strings.NewReader(long[:block]), true, nil},
		"nothing at all":          {strings.NewReader(""), strings.NewReader(""), true, nil},
		"another at the end":      {strings.NewReader(long + "a"), strings.NewReader(long + "b"), false, nil},
		"another at the start":    {strings.NewReader("a" + long), strings.NewReader("b" + long), false, nil},
		"one can't be read":       {iotest.ErrReader(refused), strings.NewReader(long), false, refused},
		"the other can't be read": {strings.NewReader(long), iotest.ErrReader(refused), false, refused},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			same, err := isSame(tc.one, tc.other)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, same)
		})
	}
}

func printed(
	t *testing.T,
	text string,
) (*recording, *os.Root) {
	t.Helper()
	root := rootWith(t, "")
	require.NoError(t, root.WriteFile("one.log", []byte(text), 0o600))
	return newRecording(root.Name(), "one", 10), root
}

func TestBeginAfter_WhatWasPrintedMeanwhile_IsKeptToo(
	t *testing.T,
) {
	r, root := printed(t, "0123456789ab")
	half, err := r.copyEnd(root, 12)
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("one.log", []byte("0123456789abcd"), 0o600))

	hasTrimmed, err := r.beginAfter(root, half)

	require.NoError(t, err)
	assert.True(t, hasTrimmed)
	kept, err := root.ReadFile("one.old")
	require.NoError(t, err)
	assert.Equal(t, "23456789abcd", string(kept))
	assert.Equal(t, []int64{2, 14}, []int64{r.oldest, r.base})
}

func TestBeginAfter_WhatWasPrintedMeanwhileCannotBeKept_NothingIsDropped(
	t *testing.T,
) {
	r, root := printed(t, "0123456789ab")
	require.NoError(t, root.Mkdir("one.old-2", 0o700))

	hasTrimmed, err := r.beginAfter(root, copied{suffix: ".old-2", from: 2, to: 12})

	require.ErrorContains(t, err, "recording: older half")
	assert.False(t, hasTrimmed)
	left, err := root.ReadFile("one.log")
	require.NoError(t, err)
	assert.Equal(t, "0123456789ab", string(left))
	assert.Equal(t, []string{"", ""}, []string{r.older, r.stray})
}
