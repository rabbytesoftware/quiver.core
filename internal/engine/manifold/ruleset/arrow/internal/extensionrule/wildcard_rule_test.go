package extensionrule_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionrule"
)

func TestWildcardRule_Validate(
	t *testing.T,
) {
	refusedIn := func(field string) aerrors.RuleError {
		return aerrors.RuleError{Field: field, Rule: "invalid_wildcard", Message: "a text must not be empty or hold two * in a row"}
	}
	testCases := []struct {
		name  string
		rules map[string]domain.StepRule
		want  aerrors.RuleErrors
	}{
		{name: "no texts", rules: map[string]domain.StepRule{"stop": {}}},
		{name: "texts", rules: map[string]domain.StepRule{"install": {Fetch: []string{"https://*/*"}, Run: []string{"*-*", "sync"}}}},
		{
			name: "an empty text and two in a row",
			rules: map[string]domain.StepRule{
				"update":  {Run: []string{"add *", "add **"}},
				"install": {Fetch: []string{""}, Run: []string{"***"}},
			},
			want: aerrors.RuleErrors{
				refusedIn("extensions.theme.install.fetch"),
				refusedIn("extensions.theme.install.run"),
				refusedIn("extensions.theme.update.run"),
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			manifest := domain.Arrow{Extensions: []domain.ExtensionType{{Key: "theme", Rules: tc.rules}}}

			assert.Equal(t, tc.want, extensionrule.WildcardRule{}.Validate(&manifest, nil))
		})
	}
}
