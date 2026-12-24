package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestLoad_CoreEndedWhileANewHalfBegan_GivesEachTextOnce(
	t *testing.T,
) {
	const label = `{"dropped":false,"repeated":12}`
	tests := map[string]struct {
		older   string
		current string
		want    recording.Kept
	}{
		"before the older half was there": {"", "0123456789ab", recording.Kept{Text: []byte("0123456789ab"), Next: 12}},
		"before the older half was replaced": {
			"earlier", "0123456789ab",
			recording.Kept{Text: []byte("earlier0123456789ab"), Next: 19, Truncated: true},
		},
		"before the file was emptied": {
			"23456789ab", "0123456789ab",
			recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true},
		},
		"and the program went on printing": {
			"23456789ab", "0123456789abcd",
			recording.Kept{Text: []byte("23456789abcd"), Next: 14, Truncated: true},
		},
		"with an older half of a larger limit": {
			"much more than there", "0123456789ab",
			recording.Kept{Text: []byte("much more than there0123456789ab")[12:], Next: 32, Truncated: true},
		},
		"after the file was emptied": {
			"23456789ab", "cd",
			recording.Kept{Text: []byte("23456789abcd"), Next: 12, Truncated: true},
		},
		"after it was emptied without an older half": {"", "cd", recording.Kept{Text: []byte("cd"), Next: 2, Truncated: true}},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			put(t, folder, "one.json", label)
			put(t, folder, "one.log", tc.current)
			put(t, folder, "one.old", tc.older)

			rec, err := recording.Load(folder, "one", half)

			require.NoError(t, err)
			assert.Equal(t, tc.want, last(t, rec, everything))
		})
	}
}

func put(
	t *testing.T,
	folder string,
	name string,
	text string,
) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600))
}

func TestLoad_CoreEndedWhileANewHalfBegan_TheNextTickEndsIt(
	t *testing.T,
) {
	folder := t.TempDir()
	put(t, folder, "one.json", `{"dropped":false,"repeated":12}`)
	put(t, folder, "one.log", "0123456789ab")
	put(t, folder, "one.old", "23456789ab")
	rec, err := recording.Load(folder, "one", half)
	require.NoError(t, err)

	require.NoError(t, rec.Tick())

	want := recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true}
	assert.Equal(t, want, last(t, rec, everything))
	again, err := recording.Load(folder, "one", half)
	require.NoError(t, err)
	want.Next = 10
	assert.Equal(t, want, last(t, again, everything))
	label, err := os.ReadFile(filepath.Join(folder, "one.json"))
	require.NoError(t, err)
	assert.JSONEq(t, `{"dropped":true}`, string(label))
}
