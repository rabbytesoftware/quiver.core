package extensionfit_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

func TestProblem_JSON(
	t *testing.T,
) {
	first := 0
	testCases := []struct {
		name string
		in   extensionfit.Problem
		want string
	}{
		{
			name: "about a step",
			in:   extensionfit.Problem{Rule: extensionfit.RuleStepNotAllowed, Method: "install", Step: &first, Text: "id"},
			want: `{"rule":"step_not_allowed","method":"install","step":0,"text":"id"}`,
		},
		{
			name: "about the whole extension",
			in:   extensionfit.Problem{Rule: extensionfit.RuleOtherParent},
			want: `{"rule":"other_parent"}`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.in)

			require.NoError(t, err)
			assert.JSONEq(t, tc.want, string(got))
		})
	}
}
