package v0

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMap_Extensions(
	t *testing.T,
) {
	const everySystem = "\ntargets: {\"*\": {}}\n"
	theme := domain.ExtensionType{
		Key: "theme", Label: "Theme", Plural: "Themes",
		Rules: map[string]domain.StepRule{"install": {Run: []string{"paint *", "colour *"}}, "stop": {}},
	}
	addon := domain.ExtensionType{
		Key: "addon", Label: "Addon", Plural: "Addons",
		Rules: map[string]domain.StepRule{
			"install": {Fetch: []string{"https://a/*"}, Run: []string{"add *"}},
			"methods": {Run: []string{"sync *"}},
		},
		Allow: []string{"ports", "dependencies"},
	}
	const (
		themeText = `theme: {label: Theme, plural: Themes, install: {run: [paint *, colour *]}, stop: {}}`
		addonText = `addon: {label: Addon, plural: Addons, install: {fetch: "https://a/*", run: add *}, methods: {run: sync *}, allow: [ports, dependencies]}`
	)
	testCases := []struct {
		name    string
		written string
		want    []domain.ExtensionType
	}{
		{name: "none"},
		{name: "in the order written", written: "extensions:\n  " + themeText + "\n  " + addonText, want: []domain.ExtensionType{theme, addon}},
		{name: "in the other order", written: "extensions:\n  " + addonText + "\n  " + themeText, want: []domain.ExtensionType{addon, theme}},
		{
			name:    "merged from an anchor",
			written: "extensions:\n  <<: &shared\n    " + addonText + "\n  " + themeText,
			want:    []domain.ExtensionType{addon, theme},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow, _, err := Map([]byte(tc.written + everySystem))

			require.NoError(t, err)
			assert.Equal(t, tc.want, arrow.Extensions)
			assert.Nil(t, arrow.Extends)
		})
	}
}

func TestMap_Extends(
	t *testing.T,
) {
	arrow, _, err := Map([]byte("extends: {arrow: github.com/char2cs/crowbar, type: theme}\ntargets: {\"*\": {}}\n"))

	require.NoError(t, err)
	assert.Equal(t, &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}, arrow.Extends)
}

func TestMap_Extensions_NotAMappingOfTypes(
	t *testing.T,
) {
	for _, written := range []string{"[theme]", "{theme: [label]}", "{theme: {install: {run: {a: b}}}}"} {
		_, _, err := Map([]byte("extensions: " + written + "\ntargets: {\"*\": {}}\n"))

		assert.Error(t, err, written)
	}
}
