package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

const half = 10

func create(
	t *testing.T,
	folder string,
	run string,
) (recording.Recording, *os.File) {
	t.Helper()
	rec, file, err := recording.Create(folder, "_execute", run, half)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	return rec, file
}

func write(
	t *testing.T,
	file *os.File,
	text string,
) {
	t.Helper()
	_, err := file.WriteString(text)
	require.NoError(t, err)
}

func kept(
	t *testing.T,
	rec recording.Recording,
) recording.Kept {
	t.Helper()
	got, err := rec.Kept()
	require.NoError(t, err)
	return got
}

func TestCreate_AgainForTheSameMethod_StartsEmpty(
	t *testing.T,
) {
	folder := filepath.Join(t.TempDir(), "arrow")
	first, file := create(t, folder, "one")
	write(t, file, "0123456789abc")
	require.NoError(t, first.Tick())
	write(t, file, "0123456789abc")
	require.NoError(t, first.Tick())

	second, next := create(t, folder, "two")
	write(t, file, "from an old child")
	write(t, next, "new")

	assert.Equal(t, recording.Kept{Run: "two", Text: []byte("new"), Next: 3}, kept(t, second))
}

func TestCreate_FolderIsAFile_Fails(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "arrow")
	require.NoError(t, os.WriteFile(path, nil, 0o600))

	rec, file, err := recording.Create(path, "_execute", "one", half)

	require.ErrorContains(t, err, "recording: folder")
	assert.Nil(t, rec)
	assert.Nil(t, file)
}

func TestCreate_NameIsTakenByAFolder_Fails(
	t *testing.T,
) {
	for _, taken := range []string{"_execute.log", "_execute.old", "_execute.json"} {
		t.Run(taken, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			require.NoError(t, os.MkdirAll(filepath.Join(folder, taken, "inside"), 0o700))

			_, _, err := recording.Create(folder, "_execute", "one", half)

			assert.ErrorContains(t, err, "recording: remove")
		})
	}
}

func TestCreate_FolderCannotBeWritten_Fails(
	t *testing.T,
) {
	folder := t.TempDir()
	require.NoError(t, os.Chmod(folder, 0o500))
	probe := os.WriteFile(filepath.Join(folder, "probe"), nil, 0o600)
	if probe == nil {
		t.Skip("this account writes wherever it wants")
	}

	_, _, err := recording.Create(folder, "_execute", "one", half)

	assert.ErrorContains(t, err, "recording: label")
}

func TestTick_UnderHalfTheLimit_TouchesNothing(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	write(t, file, "0123456789")

	require.NoError(t, rec.Tick())

	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("0123456789"), Next: 10}, kept(t, rec))
	assert.NoFileExists(t, filepath.Join(folder, "_execute.old"))
}

func TestTick_OverHalfTheLimit_StartsANewHalf(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")

	write(t, file, "0123456789ab")
	require.NoError(t, rec.Tick())
	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("23456789ab"), Next: 12, Dropped: true}, kept(t, rec))

	write(t, file, "cdef")
	require.NoError(t, rec.Tick())
	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("23456789abcdef"), Next: 16, Dropped: true}, kept(t, rec))

	write(t, file, "ghijklm")
	require.NoError(t, rec.Tick())
	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("defghijklm"), Next: 23, Dropped: true}, kept(t, rec))
}

func TestTick_FileIsGone_IsNotAnError(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, file.Close())
	require.NoError(t, os.RemoveAll(folder))

	assert.NoError(t, rec.Tick())
}

func TestTick_OlderHalfCannotBeWritten_StillEmptiesTheFile(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "_execute.tmp", "inside"), 0o700))
	write(t, file, "0123456789ab")

	require.ErrorContains(t, rec.Tick(), "recording: older half")
	write(t, file, "after")

	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("after"), Next: 17, Dropped: true}, kept(t, rec))
}

func TestTick_Always_WakesWhoWaits(
	t *testing.T,
) {
	rec, _ := create(t, t.TempDir(), "one")
	changed := rec.Changed()

	require.NoError(t, rec.Tick())

	<-changed
}

func TestRead_AcrossHalves_ContinuesWhereItWas(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "0123456789a")
	require.NoError(t, rec.Tick())
	write(t, file, "bcd")

	testCases := []struct {
		name   string
		from   int64
		limit  int64
		want   string
		wantAt int64
	}{
		{"older half", 4, 100, "456789a", 4},
		{"part of the older half", 4, 2, "45", 4},
		{"current half", 11, 100, "bcd", 11},
		{"inside the current half", 12, 1, "c", 12},
		{"what was dropped is skipped", 0, 100, "123456789a", 1},
		{"at the end", 14, 100, "", 14},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			got, at, err := rec.Read(tc.from, tc.limit)

			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
			assert.Equal(t, tc.wantAt, at)
		})
	}
}

func TestKept_FilesAreGone_Fails(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		removed string
		wantErr string
	}{
		{"older half", "_execute.old", "recording: read"},
		{"current half", "_execute.log", "recording: size"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			rec, file := create(t, folder, "one")
			write(t, file, "0123456789a")
			require.NoError(t, rec.Tick())
			require.NoError(t, file.Close())
			require.NoError(t, os.Remove(filepath.Join(folder, tc.removed)))

			_, err := rec.Kept()

			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestFinish_LaterText_IsNotPartOfTheRun(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "0123")

	_, finished := rec.End()
	assert.False(t, finished)

	changed := rec.Changed()
	rec.Finish()
	<-changed
	write(t, file, "from a child")
	rec.Finish()

	end, finished := rec.End()
	assert.True(t, finished)
	assert.Equal(t, int64(4), end)
}

func TestLoad_AfterARestart_ReadsBothHalves(
	t *testing.T,
) {
	folder := t.TempDir()
	before, file := create(t, folder, "one")
	write(t, file, "0123456789a")
	require.NoError(t, before.Tick())
	write(t, file, "bcd")

	rec, err := recording.Load(folder, "_execute", half)
	require.NoError(t, err)
	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("123456789abcd"), Next: 3, Dropped: true}, kept(t, rec))

	write(t, file, "efghijklmn")
	require.NoError(t, rec.Tick())
	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("efghijklmn"), Next: 13, Dropped: true}, kept(t, rec))
}

func TestLoad_NothingRecorded_IsNoFile(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		folder string
	}{
		{"no folder", filepath.Join(t.TempDir(), "missing")},
		{"empty folder", t.TempDir()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			rec, err := recording.Load(tc.folder, "_execute", half)

			require.ErrorIs(t, err, recording.ErrNoFile)
			assert.Nil(t, rec)
		})
	}
}

func TestLoad_LabelIsUnreadable_Fails(
	t *testing.T,
) {
	folder := t.TempDir()
	create(t, folder, "one")
	require.NoError(t, os.WriteFile(filepath.Join(folder, "_execute.json"), []byte("{"), 0o600))

	_, err := recording.Load(folder, "_execute", half)

	require.ErrorContains(t, err, "recording: label")
	assert.NotErrorIs(t, err, recording.ErrNoFile)
}

func TestLoad_LabelIsMissing_IsNoFile(
	t *testing.T,
) {
	folder := t.TempDir()
	create(t, folder, "one")
	require.NoError(t, os.Remove(filepath.Join(folder, "_execute.json")))

	_, err := recording.Load(folder, "_execute", half)

	assert.ErrorIs(t, err, recording.ErrNoFile)
}

func TestTick_LabelCannotBeWritten_StillKeepsTheLimit(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, os.Remove(filepath.Join(folder, "_execute.json")))
	require.NoError(t, os.Mkdir(filepath.Join(folder, "_execute.json"), 0o700))
	write(t, file, "0123456789ab")

	require.ErrorContains(t, rec.Tick(), "recording: label")

	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("23456789ab"), Next: 12, Dropped: true}, kept(t, rec))
}

func TestReads_FolderInPlaceOfTheFile_Fail(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, file.Close())
	require.NoError(t, os.Remove(filepath.Join(folder, "_execute.log")))
	inside := filepath.Join(folder, "_execute.log", "a", "folder", "that", "is", "not", "empty")
	require.NoError(t, os.MkdirAll(inside, 0o700))

	_, _, err := rec.Read(0, 1)

	assert.ErrorContains(t, err, "recording: read")
}

func TestLoad_OlderHalfLeadsOutside_Fails(
	t *testing.T,
) {
	folder := t.TempDir()
	create(t, folder, "one")
	if err := os.Symlink(os.TempDir(), filepath.Join(folder, "_execute.old")); err != nil {
		t.Skipf("this system makes no links: %v", err)
	}

	_, err := recording.Load(folder, "_execute", half)

	assert.ErrorContains(t, err, "recording: size")
}

func TestFinish_SizeCannotBeRead_StillEnds(
	t *testing.T,
) {
	folder := filepath.Join(t.TempDir(), "owner")
	rec, file := create(t, folder, "one")
	write(t, file, "0123")
	require.NoError(t, file.Close())
	require.NoError(t, os.RemoveAll(folder))
	require.NoError(t, os.WriteFile(folder, nil, 0o600))

	rec.Finish()

	end, finished := rec.End()
	assert.True(t, finished)
	assert.Zero(t, end)
}
