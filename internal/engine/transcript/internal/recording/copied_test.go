package recording

import (
	"os"
	"testing"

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
	v, err := r.look()
	require.NoError(t, err)
	half, err := r.copyEnd(root, v)
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("one.log", []byte("0123456789abcd"), 0o600))

	hasTrimmed, err := r.beginAfter(root, v, half)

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

	hasTrimmed, err := r.beginAfter(root, view{}, copied{suffix: ".old-2", from: 2, to: 12})

	require.ErrorContains(t, err, "recording: older half")
	assert.False(t, hasTrimmed)
	left, err := root.ReadFile("one.log")
	require.NoError(t, err)
	assert.Equal(t, "0123456789ab", string(left))
	assert.Equal(t, []string{"", ""}, []string{r.older, r.stray})
}

func TestBeginAfter_TheProgramEmptiedItsOutputMeanwhile_TheCopyIsLeftOut(
	t *testing.T,
) {
	r, root := printed(t, "0123456789ab")
	v, err := r.look()
	require.NoError(t, err)
	half, err := r.copyEnd(root, v)
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("one.log", []byte("new"), 0o600))

	hasTrimmed, err := r.beginAfter(root, v, half)

	require.NoError(t, err)
	assert.False(t, hasTrimmed)
	left, err := root.ReadFile("one.log")
	require.NoError(t, err)
	assert.Equal(t, "new", string(left))
	assert.Equal(t, []int64{12, 12, 3}, []int64{r.base, r.passed, r.seen})
	assert.Equal(t, []string{"", ""}, []string{r.older, r.stray})
}

func TestTrim_TheProgramEmptiedItsOutputSinceTheLook_IsLeftAsItIs(
	t *testing.T,
) {
	r, root := printed(t, "new")
	r.seen = 12

	hasTrimmed, err := r.trim(root)

	require.NoError(t, err)
	assert.False(t, hasTrimmed)
	assert.Equal(t, []int64{12, 12, 3}, []int64{r.base, r.passed, r.seen})
	left, err := root.ReadFile("one.log")
	require.NoError(t, err)
	assert.Equal(t, "new", string(left))
}
