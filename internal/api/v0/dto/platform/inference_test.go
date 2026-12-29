package platform_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/platform"
)

func TestInferenceDTO_JSON(
	t *testing.T,
) {
	testCases := []struct {
		name string
		dto  platform.InferenceDTO
		want string
	}{
		{
			"with a warning",
			platform.InferenceDTO{Confidence: "medium", Warnings: []string{"emulated"}},
			`{"confidence":"medium","warnings":["emulated"]}`,
		},
		{
			"no warnings is an empty list",
			platform.InferenceDTO{Confidence: "high", Warnings: []string{}},
			`{"confidence":"high","warnings":[]}`,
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
