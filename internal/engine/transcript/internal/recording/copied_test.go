package recording

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopiesIn_AreThoseOfTheRunAndTheNewestIsLast(
	t *testing.T,
) {
	root := rootWith(t, "text")
	at := time.Unix(1000, 0)
	for name, written := range map[string]time.Time{
		"one.old": at, "one.old-x": at, "two.old-12": at, "one.old-12": at.Add(time.Hour), "one.old-40": at,
	} {
		require.NoError(t, root.WriteFile(name, []byte("kept"), 0o600))
		require.NoError(t, root.Chtimes(name, written, written))
	}

	found, err := copiesIn(root, "one")

	require.NoError(t, err)
	want := []copied{
		{suffix: ".old-40", from: 40, to: 44, at: at},
		{suffix: ".old-12", from: 12, to: 16, at: at.Add(time.Hour)},
	}
	assert.Equal(t, want, found)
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
	assert.Equal(t, []int64{2, 14, 14}, []int64{r.oldest, r.olderEnd, r.base})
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
	assert.Empty(t, r.older)
	assert.Empty(t, r.strays)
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
	assert.Equal(t, []int64{0, 12, 3}, []int64{r.olderEnd, r.base, r.seen})
	assert.Empty(t, r.older)
	assert.Empty(t, r.strays)
}

func TestTrim_TheProgramEmptiedItsOutputSinceTheLook_IsLeftAsItIs(
	t *testing.T,
) {
	r, root := printed(t, "new")
	r.seen = 12

	hasTrimmed, err := r.trim(root)

	require.NoError(t, err)
	assert.False(t, hasTrimmed)
	assert.Equal(t, []int64{0, 12, 3}, []int64{r.olderEnd, r.base, r.seen})
	left, err := root.ReadFile("one.log")
	require.NoError(t, err)
	assert.Equal(t, "new", string(left))
}

func TestBeginAfterNothing_TheProgramEmptiedItsOutputMeanwhile_KeepsWhatIsNew(
	t *testing.T,
) {
	r, root := printed(t, "0123456789abcdefghij")
	v, err := r.look()
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("one.log", []byte("new"), 0o600))

	hasTrimmed, err := r.beginAfterNothing(root, v)

	require.NoError(t, err)
	assert.False(t, hasTrimmed)
	left, err := root.ReadFile("one.log")
	require.NoError(t, err)
	assert.Equal(t, "new", string(left))
	assert.Empty(t, r.strays)
}

func TestBeginAfterNothing_TheOlderHalfHasThatName_IsLeftAsItIs(
	t *testing.T,
) {
	r, root := printed(t, "0123456789abcdefghij")
	r.older = ".old-20"
	require.NoError(t, root.WriteFile("one.old-20", []byte("older"), 0o600))
	v, err := r.look()
	require.NoError(t, err)

	hasTrimmed, err := r.beginAfterNothing(root, v)

	require.ErrorIs(t, err, errNameTaken)
	assert.False(t, hasTrimmed)
	older, err := root.ReadFile("one.old-20")
	require.NoError(t, err)
	assert.Equal(t, "older", string(older))
}
