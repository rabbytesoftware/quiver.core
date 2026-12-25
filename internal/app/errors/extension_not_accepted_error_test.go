package errors_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

func TestExtensionNotAcceptedError(
	t *testing.T,
) {
	problems := []extensionfit.Problem{
		{Rule: extensionfit.RuleOtherParent},
		{Rule: extensionfit.RuleMethodNotAllowed, Method: "execute"},
	}
	err := apperrors.NewExtensionNotAccepted("github.com/acme/jira@stable", problems)

	code, sentence, detail := apperrors.Describe(fmt.Errorf("add: %w", err))

	assert.ErrorIs(t, err, apperrors.ErrExtensionNotAccepted)
	assert.Equal(t, "the arrow this extends does not accept it: github.com/acme/jira@stable: other_parent, method_not_allowed", err.Error())
	assert.Equal(t, apperrors.CodeExtensionNotAccepted, code)
	assert.Equal(t, "the arrow this extends does not accept it", sentence)
	assert.Equal(t, map[string]any{"namespaces": []string{"github.com/acme/jira@stable"}, "problems": problems}, detail)
}
