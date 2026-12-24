package extension

import (
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestStrandedError_NamesThoseThatWouldStopFitting(
	t *testing.T,
) {
	fitting := &StrandedError{}
	stranded := fitting.with(maps, notAccepted(0)).with(idle, nil).with(skins, notAccepted(1))

	code, sentence, detail := apperrors.Describe(stranded)

	assert.Equal(t, &StrandedError{}, fitting)
	assert.Equal(t, apperrors.CodeExtensionNotAccepted, code)
	assert.Equal(t, "the arrow this extends does not accept it", sentence)
	assert.Equal(t, map[string]any{
		"namespaces": []string{maps.String(), skins.String()},
		"problems":   append(notAccepted(0), notAccepted(1)...),
	}, detail)
	assert.EqualError(t, stranded, sentence+": github.com/acme/maps@stable, github.com/acme/skins@stable")
}
