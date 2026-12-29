package errors_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestNewExtensionRemoval(
	t *testing.T,
) {
	cause := apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, []domain.Namespace{"a/b/tool@v1"})

	err := fmt.Errorf("uninstall: %w", apperrors.NewExtensionRemoval("a/b/theme@v1", []domain.Namespace{"a/b/addon@v1"}, cause))

	assert.ErrorIs(t, err, apperrors.ErrDependentsExist)
	assert.ErrorContains(t, err, "a/b/theme@v1")
	code, _, detail := apperrors.Describe(err)
	assert.Equal(t, "extension_removal_failed", code)
	assert.Equal(t, map[string]any{
		"namespaces": []string{"a/b/theme@v1"},
		"removed":    []string{"a/b/addon@v1"},
		"message":    "other arrows depend on this arrow",
	}, detail)
}
