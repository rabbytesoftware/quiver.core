package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestCreate_AnotherRun_LeavesTheFirstOneAlone(
	t *testing.T,
) {
	folder := t.TempDir()
	first, file := create(t, folder, "one")
	write(t, file, "first")
	second, next := create(t, folder, "two")
	write(t, next, "new")

	assert.Equal(t, recording.Kept{Text: []byte("first"), Next: 5}, last(t, first, everything))
	assert.Equal(t, recording.Kept{Text: []byte("new"), Next: 3}, last(t, second, everything))
}

func TestCreate_CannotBeMade_Fails(
	t *testing.T,
) {
	folder := t.TempDir()
	create(t, folder, "one")
	tests := map[string]struct {
		folder string
		want   string
	}{
		"no folder":            {filepath.Join(folder, "missing"), "recording: folder"},
		"there already is one": {folder, "recording: create"},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			rec, file, err := recording.Create(tc.folder, "one", half)

			require.ErrorContains(t, err, tc.want)
			assert.Nil(t, rec)
			assert.Nil(t, file)
		})
	}
}

func TestLoad_AfterARestart_ReadsBothHalves(
	t *testing.T,
) {
	folder := t.TempDir()
	before, file := create(t, folder, "one")
	write(t, file, "0123456789a")
	require.NoError(t, before.Tick())
	write(t, file, "bcd")
	require.NoError(t, os.WriteFile(filepath.Join(folder, "one.tmp"), nil, 0o600))

	rec, err := recording.Load(folder, "one", half)
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(folder, "one.tmp"))
	assert.Equal(t, recording.Kept{Text: []byte("123456789abcd"), Next: 13, Truncated: true}, last(t, rec, everything))

	write(t, file, "efghijklmn")
	require.NoError(t, rec.Tick())
	assert.Equal(t, recording.Kept{Text: []byte("efghijklmn"), Next: 23, Truncated: true}, last(t, rec, everything))
}

func TestLoad_NothingRecorded_IsNoFile(
	t *testing.T,
) {
	tests := map[string]string{
		"no folder":    filepath.Join(t.TempDir(), "missing"),
		"empty folder": t.TempDir(),
	}

	for name, folder := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			rec, err := recording.Load(folder, "one", half)

			require.ErrorIs(t, err, recording.ErrNoFile)
			assert.Nil(t, rec)
		})
	}
}

func TestLoad_OlderHalfLeadsOutside_Fails(
	t *testing.T,
) {
	folder := t.TempDir()
	create(t, folder, "one")
	if err := os.Symlink(os.TempDir(), filepath.Join(folder, "one.old")); err != nil {
		t.Skipf("this system makes no links: %v", err)
	}

	_, err := recording.Load(folder, "one", half)

	assert.ErrorContains(t, err, "recording: size")
}

func TestPosition_GoesOnAfterATrim(
	t *testing.T,
) {
	rec, file := create(t, t.TempDir(), "one")
	write(t, file, "0123456789ab")
	assert.Equal(t, int64(12), rec.Position())

	require.NoError(t, rec.Tick())
	write(t, file, "c")

	assert.Equal(t, int64(13), rec.Position())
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

func TestResume_RunGoesOn_IsNotOverAnyMore(
	t *testing.T,
) {
	rec, _ := create(t, t.TempDir(), "one")
	rec.Finish()

	rec.Resume()

	_, finished := rec.End()
	assert.False(t, finished)
}

func TestFinish_SizeCannotBeRead_StillEnds(
	t *testing.T,
) {
	folder := filepath.Join(t.TempDir(), "owner")
	require.NoError(t, os.Mkdir(folder, 0o700))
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
