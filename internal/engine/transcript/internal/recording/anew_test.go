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

func TestAddRest_TheProgramPrintsInEveryPass_WhatWasSeenLastIsAdded(
	t *testing.T,
) {
	r, root := printed(t, "0123456789a")
	itself := copied{suffix: currentSuffix, to: 10}

	now, half, err := r.addRest(root, view{}, itself)

	require.NoError(t, err)
	assert.Equal(t, int64(11+mostPasses), now.size())
	assert.Equal(t, now.size(), half.to)
}

func TestAddRest_AfterTheLastPass_OnlyARestUpToAHalfIsAdded(
	t *testing.T,
) {
	const passed = 10 * mostPasses
	tests := map[string]struct {
		rest int
		want int
	}{
		"nothing is left":   {0, passed},
		"a half is left":    {10, passed + 10},
		"more than a half":  {11, passed},
		"it is far ahead":   {1000, passed},
		"one byte was left": {1, passed + 1},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			text := strings.Repeat("0123456789", mostPasses) + strings.Repeat("z", tc.rest)
			r, root := printed(t, text)

			now, half, err := r.addRest(root, view{}, copiedFrom(1, 0))

			require.NoError(t, err)
			kept, err := root.ReadFile("one.old-1-0")
			require.NoError(t, err)
			assert.Equal(t, text[:tc.want], string(kept))
			assert.Equal(t, []int64{int64(tc.want), int64(len(text))}, []int64{half.to, now.size()})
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
