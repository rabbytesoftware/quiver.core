package errors_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
)

func TestFromExtensionFit(
	t *testing.T,
) {
	problems := ruleset.RuleErrors{{Field: "extends.type", Rule: "unknown_extension_type", Message: "no such type"}}

	err := fmt.Errorf("add: %w", apperrors.FromExtensionFit("github.com/user/theme@v1", problems))

	assert.NotErrorIs(t, err, ruleset.ErrInvalidManifest)
	assert.ErrorContains(t, err, "github.com/user/theme@v1")
	code, _, detail := apperrors.Describe(err)
	assert.Equal(t, "extension_not_accepted", code)
	assert.Equal(t, map[string]any{
		"namespaces": []string{"github.com/user/theme@v1"},
		"problems":   []map[string]string{{"field": "extends.type", "rule": "unknown_extension_type", "message": "no such type"}},
	}, detail)
}

func TestFromExtensionFit_NoProblem(
	t *testing.T,
) {
	assert.NoError(t, apperrors.FromExtensionFit("github.com/user/theme@v1", nil))
}
