package errors_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

func TestStrandedError_NamesThoseThatWouldStopFitting(
	t *testing.T,
) {
	first, second := extensionfit.Problem{Rule: "first"}, extensionfit.Problem{Rule: "second"}
	fitting := &apperrors.StrandedError{}
	stranded := fitting.With("github.com/acme/maps@stable", []extensionfit.Problem{first}).
		With("github.com/acme/idle@stable", nil).
		With("github.com/acme/skins@stable", []extensionfit.Problem{second})

	code, sentence, detail := apperrors.Describe(stranded.OrNil())

	assert.NoError(t, fitting.OrNil())
	assert.Equal(t, apperrors.CodeExtensionNotAccepted, code)
	assert.Equal(t, "the arrow this extends does not accept it", sentence)
	assert.Equal(t, map[string]any{
		"namespaces": []string{"github.com/acme/maps@stable", "github.com/acme/skins@stable"},
		"problems":   []extensionfit.Problem{first, second},
	}, detail)
	assert.EqualError(t, stranded, sentence+": github.com/acme/maps@stable, github.com/acme/skins@stable")
}
