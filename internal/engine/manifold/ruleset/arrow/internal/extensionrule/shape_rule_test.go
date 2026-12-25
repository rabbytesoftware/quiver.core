package extensionrule_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionrule"
)

func TestShapeRule_Validate(
	t *testing.T,
) {
	const (
		oneNamespace = "arrow must be one exact namespace without a version"
		parent       = domain.Namespace("github.com/char2cs/crowbar")
	)
	testCases := []struct {
		name string
		in   domain.Arrow
		want aerrors.RuleErrors
	}{
		{name: "a whole arrow"},
		{name: "an extension", in: domain.Arrow{Extends: &domain.Extends{Arrow: parent, Type: "theme"}}},
		{
			name: "a version of the parent",
			in:   domain.Arrow{Extends: &domain.Extends{Arrow: parent + "@stable", Type: "theme"}},
			want: aerrors.RuleErrors{{Field: "extends.arrow", Rule: "invalid_extends", Message: oneNamespace}},
		},
		{
			name: "nothing written",
			in:   domain.Arrow{Extends: &domain.Extends{}},
			want: aerrors.RuleErrors{
				{Field: "extends.arrow", Rule: "invalid_extends", Message: oneNamespace},
				{Field: "extends.type", Rule: "invalid_extends", Message: "type must name a type of the arrow it extends"},
			},
		},
		{
			name: "a parent",
			in: domain.Arrow{Extensions: []domain.ExtensionType{{
				Key: "theme", Label: "Theme", Plural: "Themes",
				Rules: map[string]domain.StepRule{"install": {}},
				Allow: []allowance.Allowance{allowance.Ports, allowance.Dependencies},
			}}},
		},
		{
			name: "a type with nothing written",
			in:   domain.Arrow{Extensions: []domain.ExtensionType{{Allow: []allowance.Allowance{"expose"}}}},
			want: aerrors.RuleErrors{
				{Field: "extensions.", Rule: "invalid_extension_type", Message: "a type needs a name"},
				{Field: "extensions..label", Rule: "invalid_extension_type", Message: "label must not be empty"},
				{Field: "extensions..plural", Rule: "invalid_extension_type", Message: "plural must not be empty"},
				{Field: "extensions..install", Rule: "invalid_extension_type", Message: "install must be listed"},
				{Field: "extensions..allow", Rule: "invalid_extension_type", Message: "allow takes ports and dependencies"},
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, extensionrule.ShapeRule{}.Validate(&tc.in, nil))
		})
	}
}
