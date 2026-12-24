package errors_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestFamilyBusyError(
	t *testing.T,
) {
	err := fmt.Errorf("uninstall: %w", apperrors.NewFamilyBusy("uninstall", "github.com/acme/maps@stable", domain.ArrowStateUpdating))

	code, sentence, detail := apperrors.Describe(err)

	assert.ErrorIs(t, err, apperrors.ErrStateViolation)
	assert.Equal(t, apperrors.CodeStateViolation, code)
	assert.Equal(t, "cannot uninstall: github.com/acme/maps@stable is updating", sentence)
	assert.Equal(t, map[string]any{"namespaces": []string{"github.com/acme/maps@stable"}}, detail)
	assert.False(t, apperrors.NewFamilyBusy("uninstall", "", domain.ArrowStateUpdating).IsLeaving())
	assert.True(t, apperrors.NewFamilyBusy("uninstall", "", domain.ArrowStateUninstalling).IsLeaving())
}
