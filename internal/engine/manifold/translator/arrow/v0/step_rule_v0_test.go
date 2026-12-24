package v0

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestStepRuleV0_Decode(
	t *testing.T,
) {
	var got stepRuleV0

	require.NoError(t, yaml.Unmarshal([]byte("{fetch: a, run: [b, c]}"), &got))

	assert.Equal(t, stepRuleV0{Fetch: textsV0{"a"}, Run: textsV0{"b", "c"}}, got)
}
