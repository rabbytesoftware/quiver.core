package v0

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestExtensionsV0_UnmarshalYAML(
	t *testing.T,
) {
	var got extensionsV0

	err := yaml.Unmarshal([]byte("{b: {label: B}, a: {label: A}}"), &got)

	require.NoError(t, err)
	assert.Equal(t, extensionsV0{
		ByKey: map[string]extensionTypeV0{"a": {Label: "A"}, "b": {Label: "B"}},
		Order: []string{"b", "a"},
	}, got)
	assert.Error(t, yaml.Unmarshal([]byte("[theme]"), &got))
}
