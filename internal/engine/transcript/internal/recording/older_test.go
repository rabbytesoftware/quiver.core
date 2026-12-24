package recording_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestLoad_CoreWasKilledAtAStepOfATrim_GivesEachLineOnce(
	t *testing.T,
) {
	const (
		beats = "beat\nbeat\n"
		log   = "once\n" + beats + beats
	)
	kept := func(
		text string,
	) recording.Kept {
		return recording.Kept{Text: []byte(text), Next: int64(len(text)), Truncated: true}
	}
	whole := recording.Kept{Text: []byte(log + "beat\n"), Next: 30}
	tests := map[string]struct {
		files map[string]string
		want  recording.Kept
		after map[string]string
	}{
		"while the end was copied": {
			map[string]string{"one.log": log + "beat\n", "one.tmp": "beat\nbe"},
			whole,
			map[string]string{"one.log": log + "beat\n"},
		},
		"while it was copied for the second time": {
			map[string]string{"one.old": beats, "one.log": log, "one.tmp": "beat\nbe"},
			kept(beats + log),
			map[string]string{"one.old": beats, "one.log": log},
		},
		"when it was copied": {
			map[string]string{"one.log": log + "beat\n", "one.old-15": beats},
			kept(log + "beat\n"),
			map[string]string{"one.old": "", "one.log": log + "beat\n"},
		},
		"when it was copied for the second time": {
			map[string]string{"one.old": beats, "one.log": log, "one.old-15": beats},
			kept(log),
			map[string]string{"one.old": "", "one.log": log},
		},
		"when the file was emptied": {
			map[string]string{"one.old": "earlier\n", "one.log": "", "one.old-15": beats},
			kept(beats),
			map[string]string{"one.old": beats, "one.log": ""},
		},
		"when it was emptied, and the same is printed again": {
			map[string]string{"one.old": beats, "one.log": "new\n" + beats, "one.old-15": beats},
			kept(beats + "new\n" + beats),
			map[string]string{"one.old": beats, "one.log": "new\n" + beats},
		},
		"when it was emptied, and more than there was is printed": {
			map[string]string{"one.log": "one more\n" + beats + beats, "one.old-15": beats},
			kept("one more\n" + beats + beats),
			map[string]string{"one.old": "", "one.log": "one more\n" + beats + beats},
		},
		"when it was emptied without a copy": {
			map[string]string{"one.old": "earlier\n", "one.log": "beat\n", "one.old-25": ""},
			kept("beat\n"),
			map[string]string{"one.old": "", "one.log": "beat\n"},
		},
		"when it was emptied without a copy, and more is printed": {
			map[string]string{"one.log": log, "one.old-15": ""},
			kept(log),
			map[string]string{"one.old": "", "one.log": log},
		},
		"when all of it was done": {
			map[string]string{"one.old": beats, "one.log": log},
			kept(beats + log),
			map[string]string{"one.old": beats, "one.log": log},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := filled(t, tc.files)

			rec, err := recording.Load(folder, "one", half)

			require.NoError(t, err)
			assert.Equal(t, tc.want, last(t, rec, recording.Part{To: 1 << 20, Lines: 100, Bytes: 100}))
			assert.Equal(t, tc.after, filesIn(t, folder))
		})
	}
}

func filled(
	t *testing.T,
	files map[string]string,
) string {
	t.Helper()
	folder := t.TempDir()
	written := time.Unix(1000, 0)
	for name, text := range files {
		put(t, folder, name, text)
		require.NoError(t, os.Chtimes(filepath.Join(folder, name), written, written))
	}
	return folder
}

func TestLoad_WhatATrimLeftCannotBePutInOrder_IsReadAllTheSame(
	t *testing.T,
) {
	tests := map[string]struct {
		files    map[string]string
		obstacle string
		want     recording.Kept
	}{
		"the beginning of a copy stays": {
			map[string]string{"one.log": "0123"}, "one.tmp", recording.Kept{Text: []byte("0123"), Next: 4},
		},
		"the older half waits for its name": {
			map[string]string{"one.log": "cd", "one.old-2": "23456789ab"},
			"one.old",
			recording.Kept{Text: []byte("23456789abcd"), Next: 12, Truncated: true},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := filled(t, tc.files)
			inTheWay(t, folder, tc.obstacle)

			rec, err := recording.Load(folder, "one", half)

			require.NoError(t, err)
			assert.Equal(t, tc.want, last(t, rec, everything))
			assert.DirExists(t, filepath.Join(folder, tc.obstacle, "inside"))
		})
	}
}

func TestLoad_ACopyNobodyNeedsCannotBeEmptied_TheRunIsReadAndSaidToBeCut(
	t *testing.T,
) {
	if os.Geteuid() == 0 {
		t.Skip("nothing is forbidden to root")
	}
	folder := filled(t, map[string]string{"one.log": "0123456789ab", "one.old-2": "23456789ab"})
	require.NoError(t, os.Chmod(filepath.Join(folder, "one.old-2"), 0o400))

	rec, err := recording.Load(folder, "one", half)

	require.NoError(t, err)
	assert.Equal(t, recording.Kept{Text: []byte("0123456789ab"), Next: 12, Truncated: true}, last(t, rec, everything))
	tick(t, rec)
	assert.Equal(t, map[string]string{"one.log": "", "one.old": "23456789ab"}, filesIn(t, folder))
}

func TestTick_ACopyThatNobodyNeedsStays_TheLimitIsKeptAllTheSame(
	t *testing.T,
) {
	const stale = "one.old-2"
	folder := filled(t, map[string]string{"one.log": "0123456789ab"})
	mend := inTheWay(t, folder, stale)
	earlier := time.Unix(1, 0)
	require.NoError(t, os.Chtimes(filepath.Join(folder, stale), earlier, earlier))
	put(t, folder, "one.old", "")
	rec, err := recording.Load(folder, "one", half)
	require.NoError(t, err)
	put(t, folder, "one.log", "0123456789abc")

	hasTrimmed, err := rec.Tick()

	require.ErrorContains(t, err, "recording: remove")
	assert.True(t, hasTrimmed)
	want := recording.Kept{Text: []byte("3456789abc"), Next: 13, Truncated: true}
	assert.Equal(t, want, last(t, rec, everything))
	again, err := recording.Load(folder, "one", half)
	require.NoError(t, err)
	want.Next = 10
	assert.Equal(t, want, last(t, again, everything), "the one that stays is older than the older half")
	mend()
	remove(t, rec)
	assert.Empty(t, filesIn(t, folder))
}

func TestLoad_OlderHalfLeadsOutside_Fails(
	t *testing.T,
) {
	for _, name := range []string{"one.old", "one.old-2"} {
		folder := t.TempDir()
		create(t, folder, "one")
		if err := os.Symlink(os.TempDir(), filepath.Join(folder, name)); err != nil {
			t.Skipf("this system makes no links: %v", err)
		}

		_, err := recording.Load(folder, "one", half)

		assert.ErrorContains(t, err, "recording: size", name)
	}
}
