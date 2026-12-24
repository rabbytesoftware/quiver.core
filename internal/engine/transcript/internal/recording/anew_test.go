package recording

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
	require.NoError(t, root.Mkdir("one.old-1-2", 0o700))

	hasTrimmed, err := r.beginAfter(root, view{}, copied{suffix: ".old-1-2", from: 2, to: 10})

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

func TestStartAnew_TheProgramEmptiedItsOutputSinceTheLook_IsLeftAsItIs(
	t *testing.T,
) {
	r, root := printed(t, "new")
	r.seen = 12

	hasTrimmed, err := r.startAnew(root)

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

func TestBeginAfterNothing_ACopyIsThere_CountsOn(
	t *testing.T,
) {
	r, root := printed(t, "0123456789abcdefghij")
	r.older, r.count = ".old-3-20", 3
	require.NoError(t, root.WriteFile("one.old-3-20", []byte("older"), 0o600))
	require.NoError(t, root.MkdirAll("one.old/inside", 0o700))
	v, err := r.look()
	require.NoError(t, err)

	hasTrimmed, err := r.beginAfterNothing(root, v)

	require.ErrorContains(t, err, "recording: older half")
	assert.True(t, hasTrimmed)
	assert.Equal(t, ".old-4-20", r.older)
	assert.Empty(t, r.strays)
}

func TestAddRest_TheProgramNeverRests_EndsAllTheSame(
	t *testing.T,
) {
	tests := map[string]struct {
		text  string
		added int64
	}{
		"it prints as fast as it is copied": {"0123456789a", 1},
		"it is far ahead":                   {strings.Repeat("a", 1000), 10},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			r, root := printed(t, tc.text)
			itself := copied{suffix: currentSuffix, to: 10}

			now, half, err := r.addRest(root, view{}, itself)

			require.NoError(t, err)
			assert.Equal(t, 10+mostPasses*tc.added, half.to)
			assert.Equal(t, int64(len(tc.text))+mostPasses*tc.added, now.size())
		})
	}
}

func TestBegin_EmptiedAndFilledAgainUnnoticed_NoPlaceIsGivenTwice(
	t *testing.T,
) {
	r, root := printed(t, "0123456789a")
	v, err := r.look()
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("one.old-1-2", []byte("23456789abcd"), 0o600))
	current, err := openToEmpty(root, "one.log")
	require.NoError(t, err)
	t.Cleanup(func() { _ = current.Close() })

	_, err = r.begin(root, current, v, copied{suffix: ".old-1-2", from: 2, to: 14})

	require.NoError(t, err)
	assert.Equal(t, []int64{2, 14, 14}, []int64{r.oldest, r.olderEnd, r.base})
}

func TestBegin_WhatCouldNotBeAdded_IsMissedByWhoFollows(
	t *testing.T,
) {
	r, root := printed(t, "0123456789abcde")
	v, err := r.look()
	require.NoError(t, err)
	require.NoError(t, root.WriteFile("one.old-1-2", []byte("23456789ab"), 0o600))
	current, err := openToEmpty(root, "one.log")
	require.NoError(t, err)
	t.Cleanup(func() { _ = current.Close() })

	hasTrimmed, err := r.begin(root, current, v, copied{suffix: ".old-1-2", from: 2, to: 12})

	require.NoError(t, err)
	assert.True(t, hasTrimmed)
	assert.Equal(t, []int64{2, 12, 15}, []int64{r.oldest, r.olderEnd, r.base})
	text, at, err := r.Read(12, 100)
	require.NoError(t, err)
	assert.Empty(t, text)
	assert.Equal(t, int64(15), at, "further than asked says that something is missing")
}
