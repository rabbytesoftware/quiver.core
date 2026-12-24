package download_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestControl_EachCommandAsksForItsOwnChange(
	t *testing.T,
) {
	testCases := []struct {
		command string
		asked   string
		says    string
	}{
		{"pause", "POST /v0/download/a/pause", "✓ paused a\n"},
		{"resume", "POST /v0/download/a/resume", "✓ resumed a\n"},
		{"now", `POST /v0/download/a/move{"position":0}`, "✓ moved to the front a\n"},
		{"cancel", "DELETE /v0/download/a", "✓ cancelled a\n"},
	}
	for _, tc := range testCases {
		t.Run(tc.command, func(t *testing.T) {
			d := &daemon{status: http.StatusOK, answer: `{"success":true}`}

			out, err := run(t, d, "table", tc.command, "a")

			require.NoError(t, err)
			assert.Equal(t, tc.says, out)
			assert.Equal(t, []string{tc.asked}, d.asked)
		})
	}
}

func TestControl_ARefusalIsTheCommandsError(
	t *testing.T,
) {
	d := &daemon{
		status: http.StatusUnprocessableEntity,
		answer: `{"success":false,"code":"download_not_front","error":"only the first download can be paused"}`,
	}

	_, err := run(t, d, "table", "pause", "a")

	assert.ErrorContains(t, err, "only the first download can be paused")
}

func TestControl_NeedsAJob(
	t *testing.T,
) {
	d := &daemon{}

	_, err := run(t, d, "table", "pause")

	require.Error(t, err)
	assert.Empty(t, d.asked)
}
