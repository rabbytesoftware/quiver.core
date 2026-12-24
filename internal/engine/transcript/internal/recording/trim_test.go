package recording_test

import (
	"os"
	"path/filepath"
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

	require.NoError(t, rec.Tick())

	assert.Equal(t, recording.Kept{Text: []byte("0123456789"), Next: 10}, last(t, rec, everything))
	assert.NoFileExists(t, filepath.Join(folder, "one.old"))
}

func TestTick_OverHalfTheLimit_StartsANewHalf(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")

	write(t, file, "0123456789ab")
	require.NoError(t, rec.Tick())
	assert.Equal(t, recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true}, last(t, rec, everything))

	write(t, file, "cdef")
	require.NoError(t, rec.Tick())
	assert.Equal(t, recording.Kept{Text: []byte("23456789abcdef"), Next: 16, Truncated: true}, last(t, rec, everything))

	write(t, file, "ghijklm")
	require.NoError(t, rec.Tick())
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

			require.NoError(t, rec.Tick())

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

	assert.NoError(t, rec.Tick())
}

func TestTick_Always_WakesWhoWaits(
	t *testing.T,
) {
	rec, _ := create(t, t.TempDir(), "one")
	changed := rec.Changed()

	require.NoError(t, rec.Tick())

	<-changed
}

func TestTick_OlderHalfCannotBeWritten_StillEmptiesTheFile(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "one.tmp", "inside"), 0o700))
	write(t, file, "0123456789ab")

	require.ErrorContains(t, rec.Tick(), "recording: older half")
	write(t, file, "after")

	assert.Equal(t, recording.Kept{Text: []byte("after"), Next: 17, Truncated: true}, last(t, rec, everything))
}

func TestTick_LabelCannotBeWritten_StillKeepsTheLimit(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, os.Mkdir(filepath.Join(folder, "one.json.new"), 0o700))
	write(t, file, "0123456789ab")

	require.ErrorContains(t, rec.Tick(), "note: write")

	assert.Equal(t, recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true}, last(t, rec, everything))
}

func TestTick_LabelCouldNotBeWritten_TriesAgainThoughNothingMoreIsPrinted(
	t *testing.T,
) {
	folder := t.TempDir()
	inTheWay := filepath.Join(folder, "one.json.new")
	rec, file := create(t, folder, "one")
	require.NoError(t, os.Mkdir(inTheWay, 0o700))
	write(t, file, "0123456789ab")
	require.ErrorContains(t, rec.Tick(), "recording: label")
	require.NoError(t, os.Remove(inTheWay))
	require.NoError(t, rec.Tick())

	again, err := recording.Load(folder, "one", half)

	require.NoError(t, err)
	assert.Equal(t, recording.Kept{Text: []byte("23456789ab"), Next: 10, Truncated: true}, last(t, again, everything))
}

func TestTick_FileCannotBeEmptied_GivesEachTextOnce(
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

	require.ErrorContains(t, rec.Tick(), "recording: empty")
	assert.Equal(t, recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true}, last(t, rec, everything))
	write(t, file, "cd")
	assert.Equal(t, recording.Kept{Text: []byte("23456789abcd"), Next: 14, Truncated: true}, last(t, rec, everything))

	require.NoError(t, os.Chmod(current, 0o600))
	require.NoError(t, rec.Tick())
	assert.Equal(t, recording.Kept{Text: []byte("456789abcd"), Next: 14, Truncated: true}, last(t, rec, everything))
}

func TestTick_FileCannotBeEmptiedAndCoreEndsInTheNext_GivesEachTextOnce(
	t *testing.T,
) {
	if os.Geteuid() == 0 {
		t.Skip("nothing is forbidden to root")
	}
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	current, older := filepath.Join(folder, "one.log"), filepath.Join(folder, "one.old")
	write(t, file, "0123456789ab")
	require.NoError(t, os.Chmod(current, 0o400))
	require.Error(t, rec.Tick())
	before, err := os.ReadFile(older)
	require.NoError(t, err)
	require.Equal(t, "23456789ab", string(before))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "one.tmp", "inside"), 0o700))
	write(t, file, "cd")

	require.Error(t, rec.Tick())

	assert.NoFileExists(t, older)
	require.NoError(t, os.RemoveAll(filepath.Join(folder, "one.tmp")))
	again, err := recording.Load(folder, "one", half)
	require.NoError(t, err)
	assert.Equal(t, recording.Kept{Text: []byte("0123456789abcd"), Next: 14}, last(t, again, everything))
}

func TestTick_NeitherTheLabelNorTheEmptyingWorks_KeepsNoSecondCopy(
	t *testing.T,
) {
	if os.Geteuid() == 0 {
		t.Skip("nothing is forbidden to root")
	}
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, os.Mkdir(filepath.Join(folder, "one.json.new"), 0o700))
	write(t, file, "0123456789ab")
	require.NoError(t, os.Chmod(filepath.Join(folder, "one.log"), 0o400))

	require.Error(t, rec.Tick())

	want := recording.Kept{Text: []byte("0123456789ab"), Next: 12}
	assert.Equal(t, want, last(t, rec, everything))
	again, err := recording.Load(folder, "one", half)
	require.NoError(t, err)
	assert.Equal(t, want, last(t, again, everything))
}
