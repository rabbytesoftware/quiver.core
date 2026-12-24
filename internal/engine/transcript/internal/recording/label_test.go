package recording_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestLoad_Label_SaysWhoPrints(
	t *testing.T,
) {
	tests := map[string]struct {
		label string
		want  []domainRuntime.ProcessID
	}{
		"somebody does":    {`{"run":"one","writers":[{"pid":1,"birth":"born"}]}`, []domainRuntime.ProcessID{{PID: 1, Birth: "born"}}},
		"nobody is noted":  {`{"run":"one"}`, nil},
		"it is unreadable": {"{", nil},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			folder := filled(t, map[string]string{"one.log": "text", "one.json": tc.label})

			rec, err := recording.Load(folder, "one", half)

			require.NoError(t, err)
			assert.Equal(t, tc.want, rec.Writers())
			assert.Equal(t, recording.Kept{Text: []byte("text"), Next: 4}, last(t, rec, everything))
		})
	}
}
