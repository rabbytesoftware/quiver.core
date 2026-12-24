package download_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
)

func TestFailureDTO_JSON(
	t *testing.T,
) {
	testCases := []struct {
		name string
		dto  download.FailureDTO
		want string
	}{
		{
			"with what it is about",
			download.FailureDTO{
				Code: "checksum_mismatch", Message: "a file is not the one the manifest names",
				Detail: map[string]any{"url": "https://example.com/crowbar.zip"},
			},
			`{"code":"checksum_mismatch","message":"a file is not the one the manifest names","detail":{"url":"https://example.com/crowbar.zip"}}`,
		},
		{
			"without a detail",
			download.FailureDTO{Code: "step_failed", Message: "a step of the arrow failed"},
			`{"code":"step_failed","message":"a step of the arrow failed"}`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(tc.dto)

			require.NoError(t, err)
			assert.Equal(t, tc.want, string(body))
		})
	}
}
