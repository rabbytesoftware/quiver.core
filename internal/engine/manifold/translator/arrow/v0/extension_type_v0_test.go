package v0

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestExtensionTypeV0_Decode(
	t *testing.T,
) {
	var got extensionTypeV0

	require.NoError(t, yaml.Unmarshal([]byte("{label: L, plural: P, stop: {}, allow: [ports]}"), &got))

	assert.Equal(t, extensionTypeV0{Label: "L", Plural: "P", Stop: &stepRuleV0{}, Allow: []string{"ports"}}, got)
}
