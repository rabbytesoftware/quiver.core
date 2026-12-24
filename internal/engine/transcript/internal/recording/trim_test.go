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

func TestTick_AStepCannotBeDone_LosesNothingWithoutSayingSo(
	t *testing.T,
) {
	whole := recording.Kept{Text: []byte("0123456789ab"), Next: 12}
	tests := map[string]struct {
		obstacle string
		trims    bool
		failure  string
		want     recording.Kept
		files    map[string]string
	}{
		"the end can't be copied": {
			"one.tmp", true, "recording: older half",
			recording.Kept{Next: 12, Truncated: true},
			map[string]string{"one.log": "", "one.old": ""},
		},
		"the copy can't be named": {
			"one.old-2", true, "recording: older half",
			recording.Kept{Next: 12, Truncated: true},
			map[string]string{"one.log": "", "one.old": ""},
		},
		"the older half can't be replaced": {
			"one.old", true, "recording: older half",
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
			write(t, file, "0123456789ab")
			require.Equal(t, whole, last(t, rec, everything))
			mend := inTheWay(t, folder, tc.obstacle)

			hasTrimmed, err := rec.Tick()

			mend()
			require.ErrorContains(t, err, tc.failure)
			assert.Equal(t, tc.trims, hasTrimmed)
			assert.Equal(t, tc.want, last(t, rec, everything))
			assert.Equal(t, tc.files, filesIn(t, folder))
		})
	}
}

func TestTick_NothingCanBeWritten_KeepsTheTextAndSaysSo(
	t *testing.T,
) {
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("a folder's rights forbid nothing here")
	}
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	write(t, file, "0123456789ab")
	require.NoError(t, os.Chmod(folder, 0o500))
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	hasTrimmed, err := rec.Tick()
	require.ErrorContains(t, err, "recording: create")
	assert.False(t, hasTrimmed)
	assert.Equal(t, recording.Kept{Text: []byte("0123456789ab"), Next: 12}, last(t, rec, everything))

	require.NoError(t, os.Chmod(folder, 0o700))
	tick(t, rec)
	assert.Equal(t, recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true}, last(t, rec, everything))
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

func TestTick_TheOlderHalfWaitsForItsName_GetsItBeforeTheNextTrim(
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
	require.ErrorContains(t, err, "recording: older half")
	assert.False(t, hasTrimmed)
	assert.Equal(t, recording.Kept{Text: []byte("456789abcdefghijklmn"), Next: 24, Truncated: true}, last(t, rec, everything))

	mend()
	tick(t, rec)
	assert.Equal(t, map[string]string{"one.log": "", "one.old": "efghijklmn"}, filesIn(t, folder))
}
