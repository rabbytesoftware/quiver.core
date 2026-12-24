package v0

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
)

const parentOfTwoTypes = `extensions:
  theme:
    label: Theme
    plural: Themes
    install:
      run: [paint *, colour *]
    stop: {}
  extension:
    label: Extension
    plural: Extensions
    install: {fetch: "https://a/*", run: add *}
    update: {run: renew *}
    uninstall: {run: drop *}
    execute: {run: serve *}
    methods: {run: sync *}
    allow: [ports, dependencies]
targets: {"*": {}}
`

func TestMap_Extensions_KeepsTheParentsOrder(
	t *testing.T,
) {
	arrow, _, err := Map([]byte(parentOfTwoTypes))

	require.NoError(t, err)
	assert.Equal(t, []domain.ExtensionType{
		{
			Key: "theme", Label: "Theme", Plural: "Themes",
			Rules: map[string]domain.StepRule{"install": {Run: []string{"paint *", "colour *"}}, "stop": {}},
		},
		{
			Key: "extension", Label: "Extension", Plural: "Extensions",
			Rules: map[string]domain.StepRule{
				"install":   {Fetch: []string{"https://a/*"}, Run: []string{"add *"}},
				"update":    {Run: []string{"renew *"}},
				"uninstall": {Run: []string{"drop *"}},
				"execute":   {Run: []string{"serve *"}},
				"methods":   {Run: []string{"sync *"}},
			},
			Allow: []allowance.Allowance{allowance.Ports, allowance.Dependencies},
		},
	}, arrow.Extensions)
}

func TestMap_NoExtensions(
	t *testing.T,
) {
	arrow, _, err := Map([]byte("targets: {\"*\": {}}\n"))

	require.NoError(t, err)
	assert.Nil(t, arrow.Extensions)
}
