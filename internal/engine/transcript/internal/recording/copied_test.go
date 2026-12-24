package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestLoad_CoreEndedWithACopyOfTheOlderHalf_KeepsWhatIsNowhereElse(
	t *testing.T,
) {
	tests := map[string]struct {
		label   string
		older   string
		current string
		copied  string
		want    recording.Kept
	}{
		"before anything was copied": {
			`{"dropped":true}`, "earlier ", "0123", "",
			recording.Kept{Text: []byte("earlier 0123"), Next: 12, Truncated: true},
		},
		"while it was copied": {
			`{"dropped":true}`, "earlier ", "0123456789ab", "2345",
			recording.Kept{Text: []byte("earlier 0123456789ab"), Next: 20, Truncated: true},
		},
		"before the file was emptied, and the program went on": {
			`{"dropped":false}`, "", "0123456789abcd", "23456789ab",
			recording.Kept{Text: []byte("0123456789abcd"), Next: 14},
		},
		"after the file was emptied": {
			`{"dropped":false}`, "", "", "23456789ab",
			recording.Kept{Text: []byte("23456789ab"), Next: 10, Truncated: true},
		},
		"after the file was emptied, and the program went on": {
			`{"dropped":false,"repeated":12}`, "earlier ", "cd", "23456789ab",
			recording.Kept{Text: []byte("23456789abcd"), Next: 12, Truncated: true},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			put(t, folder, "one.json", tc.label)
			put(t, folder, "one.log", tc.current)
			put(t, folder, "one.old", tc.older)
			put(t, folder, "one.tmp", tc.copied)

			rec, err := recording.Load(folder, "one", half)

			require.NoError(t, err)
			assert.Equal(t, tc.want, last(t, rec, everything))
			assert.NoFileExists(t, filepath.Join(folder, "one.tmp"))
		})
	}
}

func TestLoad_TheCopyCannotBeRead_IsAnError(
	t *testing.T,
) {
	folder := t.TempDir()
	put(t, folder, "one.log", "0123")
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "one.tmp", "inside"), 0o700))

	_, err := recording.Load(folder, "one", half)

	assert.Error(t, err)
}
