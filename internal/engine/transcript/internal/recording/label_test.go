package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func label(
	t *testing.T,
	folder string,
	text string,
) {
	t.Helper()
	if text == "" {
		return
	}
	require.NoError(t, os.WriteFile(filepath.Join(folder, "one.json"), []byte(text), 0o600))
}

func TestLoad_Label_SaysWhetherTextWasDropped(
	t *testing.T,
) {
	tests := map[string]struct {
		label string
		want  bool
	}{
		"nothing was":      {"", false},
		"some was":         {`{"dropped":true}`, true},
		"it is unreadable": {"{", true},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := t.TempDir()
			create(t, folder, "one")
			label(t, folder, tc.label)

			rec, err := recording.Load(folder, "one", half)

			require.NoError(t, err)
			assert.Equal(t, tc.want, last(t, rec, everything).Truncated)
		})
	}
}
