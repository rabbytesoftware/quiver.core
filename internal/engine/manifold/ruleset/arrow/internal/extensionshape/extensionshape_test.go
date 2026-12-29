package extensionshape_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionshape"
)

func TestExtensionShape(
	t *testing.T,
) {
	const (
		oneNamespace = "arrow must be one exact namespace without a version"
		badText      = "a text must not be empty or hold two * in a row"
		parent       = domain.Namespace("github.com/char2cs/crowbar")
	)
	extending := func(arrow domain.Namespace) domain.Arrow {
		return domain.Arrow{Extending: domain.Extending{Extends: &domain.Extends{Arrow: arrow, Type: "theme"}}}
	}
	accepting := func(rules map[string]domain.StepRule) domain.Arrow {
		return domain.Arrow{Extending: domain.Extending{Extensions: []domain.ExtensionType{{Key: "theme", Label: "Theme", Plural: "Themes", Rules: rules}}}}
	}
	badParent := aerrors.RuleErrors{{Field: "extends.arrow", Rule: "invalid_extends", Message: oneNamespace}}
	testCases := []struct {
		name string
		in   domain.Arrow
		want aerrors.RuleErrors
	}{
		{name: "an arrow without either"},
		{name: "an extension", in: extending(parent)},
		{name: "a version of the parent", in: extending(parent + "@stable"), want: badParent},
		{name: "many parents", in: extending("github.com/char2cs/*"), want: badParent},
		{name: "half a namespace", in: extending("char2cs/crowbar"), want: badParent},
		{
			name: "an extension of nothing",
			in:   domain.Arrow{Extending: domain.Extending{Extends: &domain.Extends{}}},
			want: append(badParent, aerrors.RuleError{
				Field: "extends.type", Rule: "invalid_extends", Message: "type must name a type of the arrow it extends",
			}),
		},
		{name: "a parent", in: accepting(map[string]domain.StepRule{"install": {Fetch: []string{"https://a/*"}, Run: []string{"add *"}}})},
		{
			name: "a type without names",
			in:   domain.Arrow{Extending: domain.Extending{Extensions: []domain.ExtensionType{{}}}},
			want: aerrors.RuleErrors{
				{Field: "extensions.", Rule: "invalid_extension_type", Message: "a type needs a name"},
				{Field: "extensions..label", Rule: "invalid_extension_type", Message: "label must not be empty"},
				{Field: "extensions..plural", Rule: "invalid_extension_type", Message: "plural must not be empty"},
			},
		},
		{
			name: "texts nothing can fit",
			in:   accepting(map[string]domain.StepRule{"stop": {Run: []string{"a **"}}, "install": {Fetch: []string{""}}}),
			want: aerrors.RuleErrors{
				{Field: "extensions.theme.install.fetch", Rule: "invalid_wildcard", Message: badText},
				{Field: "extensions.theme.stop.run", Rule: "invalid_wildcard", Message: badText},
			},
		},
		{
			name: "a value of another arrow",
			in:   accepting(map[string]domain.StepRule{"install": {Run: []string{"${PARENT_PATH}/a *", "a ${github.com/a/b.PATH}"}}}),
			want: aerrors.RuleErrors{{
				Field: "extensions.theme.install.run", Rule: "foreign_value", Message: "a text must not name a value of another arrow",
			}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, extensionshape.ExtensionShape(&tc.in))
		})
	}
}
