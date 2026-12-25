package v0

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestExtendsV0_Decode(
	t *testing.T,
) {
	var got extendsV0

	require.NoError(t, yaml.Unmarshal([]byte("{arrow: a, type: b}"), &got))

	assert.Equal(t, extendsV0{Arrow: "a", Type: "b"}, got)
}
