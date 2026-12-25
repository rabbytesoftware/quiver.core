package domain

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStepRule_JSON(
	t *testing.T,
) {
	testCases := []struct {
		name string
		in   StepRule
		want string
	}{
		{name: "no text", want: `{}`},
		{
			name: "both kinds",
			in:   StepRule{Fetch: []string{"https://a/*"}, Run: []string{"add *"}},
			want: `{"fetch":["https://a/*"],"run":["add *"]}`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			written, err := json.Marshal(tc.in)
			require.NoError(t, err)
			assert.JSONEq(t, tc.want, string(written))

			var read StepRule
			require.NoError(t, json.Unmarshal(written, &read))
			assert.Equal(t, tc.in, read)
		})
	}
}
