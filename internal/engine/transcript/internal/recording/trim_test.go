package recording_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestTick_UnderHalfTheLimit_TouchesNothing(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	write(t, file, "0123456789")

	tick(t, rec)

	assert.Equal(t, recording.Kept{Text: []byte("0123456789"), Next: 10}, last(t, rec, everything))
	assert.NoFileExists(t, filepath.Join(folder, "one.old"))
}

func TestTick_OverHalfTheLimit_StartsANewHalf(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")

	write(t, file, "0123456789ab")
	tick(t, rec)
	assert.Equal(t, recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true}, last(t, rec, everything))

	write(t, file, "cdef")
	tick(t, rec)
	assert.Equal(t, recording.Kept{Text: []byte("23456789abcdef"), Next: 16, Truncated: true}, last(t, rec, everything))

	write(t, file, "ghijklm")
	tick(t, rec)
	assert.Equal(t, recording.Kept{Text: []byte("defghijklm"), Next: 23, Truncated: true}, last(t, rec, everything))
}

func TestTick_WhatIsKept_BeginsWhereItCanBeRead(
	t *testing.T,
) {
	tests := map[string]struct {
		printed string
		want    string
	}{
		"at a line":            {"one two\nthree\nfour\n", "four\n"},
		"at a whole letter":    {"0123€45678901", "45678901"},
		"not inside a colour":  {"0\x1b[1;31mred12", "red12"},
		"at a line drawn anew": {"loading 10%\r20%\r30%", "20%\r30%"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			rec, file := create(t, t.TempDir(), "one")
			write(t, file, tc.printed)

			tick(t, rec)

			assert.Equal(t, tc.want, string(last(t, rec, everything).Text))
		})
	}
}

func TestTick_FileIsGone_IsNotAnError(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, file.Close())
	require.NoError(t, os.Remove(filepath.Join(folder, "one.log")))

	tick(t, rec)
}

func TestTick_Always_WakesWhoWaits(
	t *testing.T,
) {
	rec, _ := create(t, t.TempDir(), "one")
	changed := rec.Changed()

	tick(t, rec)

	<-changed
}

func failTimes(
	t *testing.T,
	rec recording.Recording,
	count int,
	kept recording.Kept,
) {
	t.Helper()
	for range count {
		hasTrimmed, err := rec.Tick()
		require.Error(t, err)
		require.False(t, hasTrimmed)
		require.Equal(t, kept, last(t, rec, everything))
	}
}

func TestTick_AFailureThatPassesAtTheLimit_CostsNothingThen(
	t *testing.T,
) {
	const printed = "0123456789abcdefghij"
	rec, file := create(t, t.TempDir(), "one")
	folder := rec.Folder()
	write(t, file, printed)
	mend := inTheWay(t, folder, "one.tmp")
	failTimes(t, rec, 1, recording.Kept{Text: []byte(printed), Next: 20})
	mend()

	tick(t, rec)

	assert.Equal(t, recording.Kept{Text: []byte("abcdefghij"), Next: 20, Truncated: true}, last(t, rec, everything))
}

func TestTick_AFailureFromBeforeTheProgramEmptiedItsOutput_DoesNotCount(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "0123456789ab")
	mend := inTheWay(t, rec.Folder(), "one.tmp")
	defer mend()
	failTimes(t, rec, 1, recording.Kept{Text: []byte("0123456789ab"), Next: 12})
	require.NoError(t, file.Truncate(0))
	write(t, file, "new")
	tick(t, rec)
	write(t, file, "0123456789abcdefg")

	failTimes(t, rec, 1, recording.Kept{Text: []byte("new0123456789abcdefg"), Next: 32, Truncated: true})
}

func TestTick_AStepCannotBeDone_LosesNothingWithoutSayingSo(
	t *testing.T,
) {
	const below, atTheLimit = "0123456789ab", "0123456789abcdefghij"
	tests := map[string]struct {
		printed  string
		obstacle string
		fails    int
		trims    bool
		want     recording.Kept
		files    map[string]string
	}{
		"the end can't be copied": {
			below, "one.tmp", 3, false,
			recording.Kept{Text: []byte(below), Next: 12},
			map[string]string{"one.log": below},
		},
		"the copy can't be named": {
			below, "one.old-2", 3, false,
			recording.Kept{Text: []byte(below), Next: 12},
			map[string]string{"one.log": below},
		},
		"the end can't be copied and the limit is reached": {
			atTheLimit, "one.tmp", 1, true,
			recording.Kept{Next: 20, Truncated: true},
			map[string]string{"one.log": "", "one.old": ""},
		},
		"the copy can't be named and the limit is reached": {
			atTheLimit, "one.old-10", 1, true,
			recording.Kept{Next: 20, Truncated: true},
			map[string]string{"one.log": "", "one.old": ""},
		},
		"the older half can't be replaced": {
			below, "one.old", 0, true,
			recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true},
			map[string]string{"one.log": "", "one.old-2": "23456789ab"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			rec, file := create(t, folder, "one")
			write(t, file, tc.printed)
			mend := inTheWay(t, folder, tc.obstacle)

			failTimes(t, rec, tc.fails, recording.Kept{Text: []byte(tc.printed), Next: int64(len(tc.printed))})

			hasTrimmed, err := rec.Tick()

			mend()
			require.ErrorContains(t, err, "recording: older half")
			assert.Equal(t, tc.trims, hasTrimmed)
			assert.Equal(t, tc.want, last(t, rec, everything))
			assert.Equal(t, tc.files, filesIn(t, folder))
		})
	}
}

func TestTick_TheProgramEmptiedItsOutput_SaysThatItIsCutAndGoesOn(
	t *testing.T,
) {
	tests := map[string]struct {
		before  string
		looks   int
		after   string
		want    recording.Kept
		newest  string
		current string
	}{
		"after a look":              {"012345", 1, "new", recording.Kept{Text: []byte("new"), Next: 9, Truncated: true}, "new", "new"},
		"after it was read":         {"012345", 0, "new", recording.Kept{Text: []byte("new"), Next: 9, Truncated: true}, "new", "new"},
		"after nothing was printed": {"012345", 1, "", recording.Kept{Next: 6, Truncated: true}, "", ""},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			rec, file := create(t, folder, "one")
			write(t, file, tc.before)
			known, at, err := rec.Read(0, 100)
			require.NoError(t, err)
			require.Equal(t, tc.before, string(known))
			tickTimes(t, rec, tc.looks)
			require.NoError(t, file.Truncate(0))
			write(t, file, tc.after)

			assert.Equal(t, tc.want, last(t, rec, everything), "before the next look")
			tick(t, rec)

			assert.Equal(t, tc.want, last(t, rec, everything))
			goesOn, from, err := rec.Read(at+int64(len(known)), 100)
			require.NoError(t, err)
			assert.Equal(t, at+int64(len(known)), from)
			assert.Equal(t, tc.newest, string(goesOn))
			assert.Equal(t, map[string]string{"one.log": tc.current, "one.old": ""}, filesIn(t, folder))
		})
	}
}

func tickTimes(
	t *testing.T,
	rec recording.Recording,
	count int,
) {
	t.Helper()
	for range count {
		tick(t, rec)
	}
}

func TestReads_TheProgramEmptiedItsOutputAndPrintsOn_ItIsNotForgottenBeforeTheNextLook(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "012345")
	require.Equal(t, int64(6), rec.Position())
	require.NoError(t, file.Truncate(0))
	write(t, file, "new")
	require.Equal(t, int64(9), rec.Position())

	write(t, file, "abcde")

	want := recording.Kept{Text: []byte("newabcde"), Next: 14, Truncated: true}
	assert.Equal(t, want, last(t, rec, everything))
	text, from, err := rec.Read(9, 100)
	require.NoError(t, err)
	assert.Equal(t, "abcde", string(text))
	assert.Equal(t, int64(9), from)
	text, from, err = rec.Read(20, 100)
	require.NoError(t, err)
	assert.Empty(t, text)
	assert.Equal(t, int64(20), from)
	tick(t, rec)
	assert.Equal(t, want, last(t, rec, everything))
}

func TestLast_PartsOfARunThatEmptiedItsOutput_ShowTheirOwnTextOnly(
	t *testing.T,
) {
	tests := map[string]struct {
		from int64
		to   int64
		want recording.Kept
	}{
		"the whole run":                {0, everything.To, recording.Kept{Text: []byte("23456789abnew"), Next: 19, Truncated: true}},
		"a step that ended before":     {4, 8, recording.Kept{Text: []byte("4567"), Next: 8, Truncated: true}},
		"one whose text is gone":       {13, 15, recording.Kept{Next: 16, Truncated: true}},
		"one that emptied it":          {13, everything.To, recording.Kept{Text: []byte("new"), Next: 19, Truncated: true}},
		"one that began with the new":  {16, everything.To, recording.Kept{Text: []byte("new"), Next: 19, Truncated: true}},
		"one that began after the new": {17, everything.To, recording.Kept{Text: []byte("ew"), Next: 19, Truncated: true}},
		"the run up to its own end": {0, 16, recording.Kept{Text: []byte("23456789ab"), Next: 16, Truncated: true}},
		"one that comes later":         {40, everything.To, recording.Kept{Next: 19, Truncated: true}},
	}
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "0123456789ab")
	tick(t, rec)
	write(t, file, "cdef")
	tick(t, rec)
	rec.Finish()
	require.NoError(t, file.Truncate(0))
	write(t, file, "new")

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, last(t, rec, recording.Part{From: tc.from, To: tc.to, Lines: 20, Bytes: 100}))
		})
	}
}

func TestTick_TheProgramEmptiedItsOutputAfterATrim_KeepsTheOlderHalf(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "0123456789ab")
	tick(t, rec)
	write(t, file, "cde")
	tick(t, rec)
	require.NoError(t, file.Truncate(0))
	write(t, file, "f")
	tick(t, rec)

	assert.Equal(t, recording.Kept{Text: []byte("23456789abf"), Next: 16, Truncated: true}, last(t, rec, everything))
	_, from, err := rec.Read(13, 100)
	require.NoError(t, err)
	assert.Equal(t, int64(15), from, "who was behind learns that something is missing")
	assert.Equal(t, int64(16), rec.Position())
}

func TestTick_NothingCanBeWritten_KeepsTheTextAndSaysSo(
	t *testing.T,
) {
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("a folder's rights forbid nothing here")
	}
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	write(t, file, "0123456789abcdefghij")
	require.NoError(t, os.Chmod(folder, 0o500))
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	failTimes(t, rec, 1, recording.Kept{Text: []byte("0123456789abcdefghij"), Next: 20})
	hasTrimmed, err := rec.Tick()
	require.ErrorContains(t, err, "recording: create")
	assert.False(t, hasTrimmed)
	assert.Equal(t, recording.Kept{Text: []byte("0123456789abcdefghij"), Next: 20}, last(t, rec, everything))

	require.NoError(t, os.Chmod(folder, 0o700))
	tick(t, rec)
	assert.Equal(t, recording.Kept{Text: []byte("abcdefghij"), Next: 20, Truncated: true}, last(t, rec, everything))
}

func TestTick_FileCannotBeEmptied_KeepsAllOfIt(
	t *testing.T,
) {
	if os.Geteuid() == 0 {
		t.Skip("nothing is forbidden to root")
	}
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	current := filepath.Join(folder, "one.log")
	write(t, file, "0123456789ab")
	require.NoError(t, os.Chmod(current, 0o400))

	hasTrimmed, err := rec.Tick()
	require.ErrorContains(t, err, "recording: empty")
	assert.False(t, hasTrimmed)
	write(t, file, "cd")
	assert.Equal(t, recording.Kept{Text: []byte("0123456789abcd"), Next: 14}, last(t, rec, everything))
	assert.Equal(t, map[string]string{"one.log": "0123456789abcd"}, filesIn(t, folder))

	require.NoError(t, os.Chmod(current, 0o600))
	tick(t, rec)
	assert.Equal(t, recording.Kept{Text: []byte("456789abcd"), Next: 14, Truncated: true}, last(t, rec, everything))
}

func TestTick_TheOlderHalfWaitsForItsName_TheLimitIsKeptAllTheSame(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	write(t, file, "0123456789ab")
	mend := inTheWay(t, folder, "one.old")
	_, err := rec.Tick()
	require.Error(t, err)
	write(t, file, "cdefghijklmn")
	hasTrimmed, err := rec.Tick()
	require.ErrorContains(t, err, "still has the name")
	require.False(t, hasTrimmed)
	require.Equal(t, recording.Kept{Text: []byte("456789abcdefghijklmn"), Next: 24, Truncated: true}, last(t, rec, everything))
	write(t, file, "o")

	hasTrimmed, err = rec.Tick()

	mend()
	require.ErrorContains(t, err, "recording: older half")
	assert.True(t, hasTrimmed)
	want := recording.Kept{Text: []byte("fghijklmno"), Next: 25, Truncated: true}
	assert.Equal(t, want, last(t, rec, everything))
	write(t, file, "pqrstuvwxyz")
	tick(t, rec)
	assert.Equal(t, map[string]string{"one.log": "", "one.old": "qrstuvwxyz"}, filesIn(t, folder))
}
